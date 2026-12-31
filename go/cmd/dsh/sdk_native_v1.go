package main

import (
	"bytes"
	"encoding/json"

	"dsh-lesson/harness"
)

const nativeV1MaxInteger = int64(9_007_199_254_740_991)

type nativeV1TextRecord struct {
	Type  string   `json:"type"`
	Time  int64    `json:"time0"`
	Index int      `json:"index"`
	Gaps  []int64  `json:"dt"`
	Texts []string `json:"texts"`
}

func (record nativeV1TextRecord) lastTime() (last int64, valid bool) {
	last = record.Time
	if last < -nativeV1MaxInteger || last > nativeV1MaxInteger {
		return 0, false
	}
	for _, gap := range record.Gaps {
		if gap < -nativeV1MaxInteger || gap > nativeV1MaxInteger {
			return 0, false
		}
		last += gap
		if last < -nativeV1MaxInteger || last > nativeV1MaxInteger {
			return 0, false
		}
	}
	return last, true
}

type nativeV1Pending struct {
	at          sdkStepBoundary
	first, size int
	finished    bool
	stream      []json.RawMessage
}

func legacyV1Coordinate(value json.RawMessage) (int, bool) {
	var n *int
	err := json.Unmarshal(value, &n)
	if err != nil || n == nil || *n < 0 || int64(*n) > nativeV1MaxInteger {
		return 0, false
	}
	return *n, true
}

func legacyV1Sources(value json.RawMessage, before int) ([]int, error) {
	if value == nil {
		return nil, nil
	}
	bad := harness.Code("session_corrupt")
	var entries []json.RawMessage
	if json.Unmarshal(value, &entries) != nil || entries == nil {
		return nil, bad
	}
	result := make([]int, 0, len(entries))
	for _, entry := range entries {
		if start, ok := legacyV1Coordinate(entry); ok && start < before {
			result = append(result, start)
			continue
		}
		var span []json.RawMessage
		if json.Unmarshal(entry, &span) != nil || len(span) != 2 {
			return nil, bad
		}
		start, startOK := legacyV1Coordinate(span[0])
		end, endOK := legacyV1Coordinate(span[1])
		if !startOK || !endOK || end < start || end >= before || end-start+1 > before-len(result) {
			return nil, bad
		}
		for seq := start; seq <= end; seq++ {
			result = append(result, seq)
		}
	}
	return result, nil
}

func (pending *nativeV1Pending) add(at sdkStepBoundary, seq, count int, stream json.RawMessage, finish bool) error {
	if pending.size == 0 {
		pending.at, pending.first = at, seq
	} else if pending.at != at || pending.finished {
		return harness.Code("session_format_unsupported")
	}
	pending.size += count
	pending.finished = finish
	if len(pending.stream) > 0 {
		index := len(pending.stream) - 1
		var prior, next nativeV1TextRecord
		if json.Unmarshal(pending.stream[index], &prior) == nil && prior.Type == "text-chunks" &&
			json.Unmarshal(stream, &next) == nil && next.Type == prior.Type && next.Index == prior.Index {
			last, valid := prior.lastTime()
			if !valid || next.Time-last < -nativeV1MaxInteger || next.Time-last > nativeV1MaxInteger {
				return harness.Code("session_corrupt")
			}
			prior.Gaps = append(prior.Gaps, next.Time-last)
			prior.Gaps = append(prior.Gaps, next.Gaps...)
			prior.Texts = append(prior.Texts, next.Texts...)
			pending.stream[index], _ = json.Marshal(prior)
			return nil
		}
	}
	pending.stream = append(pending.stream, stream)
	return nil
}

func legacyV1TextRun(row nativeV3Object) (sdkStepBoundary, int, int, json.RawMessage, error) {
	bad := harness.Code("session_corrupt")
	var data struct {
		sdkStepBoundary
		Index *int      `json:"index"`
		Gaps  []*int64  `json:"dt"`
		Texts []*string `json:"texts"`
	}
	seq, valid := legacyV1Coordinate(row["seq0"])
	var time *int64
	decoder := json.NewDecoder(bytes.NewReader(row["data"]))
	decoder.DisallowUnknownFields()
	if !valid || len(row) != 4 || json.Unmarshal(row["time0"], &time) != nil || time == nil ||
		decoder.Decode(&data) != nil || data.Turn < 1 || data.Step < 1 ||
		data.Index == nil || *data.Index < 0 || data.Gaps == nil || len(data.Texts) == 0 || len(data.Gaps) != len(data.Texts)-1 {
		return sdkStepBoundary{}, 0, 0, nil, bad
	}
	record := nativeV1TextRecord{Type: "text-chunks", Time: *time, Index: *data.Index, Gaps: []int64{}, Texts: []string{}}
	for _, gap := range data.Gaps {
		if gap == nil {
			return sdkStepBoundary{}, 0, 0, nil, bad
		}
		record.Gaps = append(record.Gaps, *gap)
	}
	for _, text := range data.Texts {
		if text == nil {
			return sdkStepBoundary{}, 0, 0, nil, bad
		}
		record.Texts = append(record.Texts, *text)
	}
	if _, valid := record.lastTime(); !valid {
		return sdkStepBoundary{}, 0, 0, nil, bad
	}
	stream, _ := json.Marshal(record)
	return data.sdkStepBoundary, seq, len(record.Texts), stream, nil
}

func migrateNativeV1CompletedStreams(input []byte, id string, fromV0 bool) ([]byte, error) {
	bad := harness.Code("session_corrupt")
	unsupported := harness.Code("session_format_unsupported")
	var out bytes.Buffer
	writer := json.NewEncoder(&out)
	mapping := []int{}
	targetSeq := 0
	var pending nativeV1Pending
	for len(input) != 0 {
		line, rest, _ := bytes.Cut(input, []byte{'\n'})
		input = rest
		var row nativeV3Object
		if json.Unmarshal(line, &row) != nil || row == nil {
			return nil, bad
		}
		kind := nativeV3String(row["type"])
		if kind == "text-chunks" {
			at, seq, count, record, err := legacyV1TextRun(row)
			if err != nil || seq != len(mapping) {
				return nil, bad
			}
			if err := pending.add(at, seq, count, record, false); err != nil {
				return nil, err
			}
			for range count {
				mapping = append(mapping, -1)
			}
			continue
		}
		if kind != "assistant/chunk" && !supportsNativeV2(kind) {
			return nil, unsupported
		}
		seq, seqValid := legacyV1Coordinate(row["seq"])
		var time *int64
		if !seqValid || seq != len(mapping) || json.Unmarshal(row["time"], &time) != nil || time == nil ||
			*time < -nativeV1MaxInteger || *time > nativeV1MaxInteger {
			return nil, bad
		}
		sources, err := legacyV1Sources(row["sourceEventSeqs"], seq)
		if err != nil {
			return nil, err
		}
		payload := row["data"]
		if fromV0 {
			payload, err = normalizeNativeV0(kind, payload, id, seq)
			if err != nil {
				return nil, err
			}
		}
		legacy := sdkEvent{Seq: seq, Time: *time, Type: kind, Data: payload, SourceEventSeqs: sources}
		if operation, hasOp := row["surfaceOp"]; hasOp {
			if string(operation) == `"append"` {
				legacy.SurfaceOp = "append"
			} else {
				var op nativeV3Object
				if json.Unmarshal(operation, &op) != nil || len(op) != 3 || nativeV3String(op["op"]) != "replace" {
					return nil, bad
				}
				first, firstOK := legacyV1Coordinate(op["start"])
				last, lastOK := legacyV1Coordinate(op["end"])
				if !firstOK || !lastOK || last < first {
					return nil, bad
				}
				legacy.SurfaceOp = map[string]any{"op": "replace", "startSeq": float64(first), "endSeq": float64(last)}
			}
		}
		if mark, supplied := row["ignorable"]; supplied {
			if string(mark) != "true" {
				return nil, bad
			}
			legacy.Ignorable = true
		}
		switch kind {
		case "assistant/chunk":
			var data struct {
				sdkStepBoundary
				Chunk json.RawMessage `json:"chunk"`
			}
			var chunk nativeV3Object
			if json.Unmarshal(legacy.Data, &data) != nil || data.Turn < 1 || data.Step < 1 ||
				json.Unmarshal(data.Chunk, &chunk) != nil || nativeV3String(chunk["type"]) == "" {
				return nil, bad
			}
			chunkType := nativeV3String(chunk["type"])
			var record json.RawMessage
			switch chunkType {
			case "text-delta":
				index, valid := legacyV1Coordinate(chunk["index"])
				var text *string
				if !valid || json.Unmarshal(chunk["text"], &text) != nil || text == nil {
					return nil, bad
				}
				record, _ = json.Marshal(nativeV1TextRecord{"text-chunks", *time, index, []int64{}, []string{*text}})
			case "finish", "block-start", "block-end", "usage":
				record, _ = json.Marshal(map[string]any{"type": "chunk", "time": *time, "chunk": data.Chunk})
			default:
				return nil, unsupported
			}
			if err := pending.add(data.sdkStepBoundary, seq, 1, record, chunkType == "finish"); err != nil {
				return nil, err
			}
			mapping = append(mapping, -1)
			continue
		case "assistant/message":
			var at sdkStepBoundary
			var data nativeV3Object
			if json.Unmarshal(legacy.Data, &at) != nil || at.Turn < 1 || at.Step < 1 ||
				json.Unmarshal(legacy.Data, &data) != nil || data == nil || data["stream"] != nil {
				return nil, bad
			}
			if pending.size > 0 && (!pending.finished || pending.at != at) || len(sources) != pending.size {
				return nil, unsupported
			}
			for index, reference := range sources {
				if reference != pending.first+index {
					return nil, unsupported
				}
			}
			if pending.stream == nil {
				pending.stream = []json.RawMessage{}
			}
			data["stream"], _ = json.Marshal(pending.stream)
			legacy.Data, _ = json.Marshal(data)
			legacy.SourceEventSeqs = nil
			pending = nativeV1Pending{}
		default:
			if pending.size != 0 {
				return nil, unsupported
			}
		}
		mapped, err := remapSDKEvent(legacy, targetSeq, func(value any) (int, error) {
			ref, ok := value.(float64)
			if !ok || ref < 0 || ref >= float64(len(mapping)) || ref != float64(int(ref)) || mapping[int(ref)] < 0 {
				return 0, bad
			}
			return mapping[int(ref)], nil
		})
		if err != nil {
			return nil, err
		}
		if op, ok := mapped.SurfaceOp.(map[string]any); ok {
			mapped.SurfaceOp = map[string]any{"op": "replace", "start": op["startSeq"], "end": op["endSeq"]}
		}
		if writer.Encode(mapped) != nil {
			return nil, bad
		}
		mapping = append(mapping, targetSeq)
		targetSeq++
	}
	if pending.size != 0 {
		return nil, unsupported
	}
	return out.Bytes(), nil
}
