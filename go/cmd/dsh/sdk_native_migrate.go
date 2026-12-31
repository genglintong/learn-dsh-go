package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"

	"dsh-lesson/harness"
)

type nativeSDKMigration struct {
	header         []byte
	root           string
	source, target string
	original       []byte
	physical       []byte
	rows           []sdkEventRow
	origin         string
	children       []nativeChildWitness
}

func nativeHistoricalPlaintext(raw []byte, compressed bool) ([]byte, error) {
	if compressed {
		plain, _, _, err := decodeNativeZstd(raw)
		return plain, err
	}
	return raw[:bytes.LastIndexByte(raw, '\n')+1], nil
}

func prepareNativeMigration(root, source, target, id string, compressed bool) (*nativeSDKMigration, error) {
	raw, err := os.ReadFile(source)
	if err != nil {
		return nil, harness.Code("session_io")
	}
	plain, err := nativeHistoricalPlaintext(raw, compressed)
	if err != nil {
		return nil, err
	}
	headerLine, events, ok := bytes.Cut(plain, []byte{'\n'})
	var header map[string]json.RawMessage
	if !ok || json.Unmarshal(headerLine, &header) != nil {
		return nil, harness.Code("session_corrupt")
	}
	filename := nativeLogName.FindStringSubmatch(filepath.Base(source))
	if filename == nil {
		return nil, harness.Code("session_corrupt")
	}
	generation := filename[1]
	if generation == "" {
		generation = "0"
	}
	if generation != string(header["version"]) {
		return nil, harness.Code("session_corrupt")
	}
	version, err := strconv.Atoi(generation)
	if err != nil || version < 0 || version > 3 {
		return nil, harness.Code("session_corrupt")
	}
	if version <= 1 {
		if header["seedLength"] != nil || header["isSeeded"] != nil {
			return nil, harness.Code("session_format_unsupported")
		}
		header["isSeeded"] = json.RawMessage("false")
	}
	if version == 2 && header["isSeeded"] == nil {
		return nil, harness.Code("session_corrupt")
	}
	seeded := string(header["isSeeded"]) == "true"
	if header["isSeeded"] != nil && !seeded && string(header["isSeeded"]) != "false" {
		return nil, harness.Code("session_corrupt")
	}
	if header["origin"] != nil || header["inheritedEventCount"] != nil && string(header["inheritedEventCount"]) != "0" ||
		seeded && version != 3 {
		return nil, harness.Code("session_format_unsupported")
	}
	if rawParent := header["parentSession"]; rawParent != nil {
		var parent *string
		if json.Unmarshal(rawParent, &parent) != nil || parent == nil {
			return nil, harness.Code("session_corrupt")
		}
	}
	children, err := collectNativeChildCatalog(root, filepath.Dir(source), id, compressed)
	if err != nil {
		return nil, err
	}
	if version < 3 && len(children) > 0 {
		return nil, harness.Code("session_format_unsupported")
	}
	var created int64
	if json.Unmarshal(header["createdAt"], &created) != nil {
		return nil, harness.Code("session_corrupt")
	}
	if version <= 2 && string(header["agentPreset"]) == `"code"` {
		header["agentPreset"] = json.RawMessage(`"ptc"`)
	}
	header["version"] = json.RawMessage("4")
	encoded, err := json.Marshal(header)
	if err != nil {
		return nil, harness.Code("session_corrupt")
	}
	newHeader := append(encoded, '\n')
	if version <= 1 {
		events, err = migrateNativeV1CompletedStreams(events, id, version == 0)
		if err != nil {
			return nil, err
		}
		version = 2
	}
	oldRows, _, err := parseNativeSDKGeneration(append(append([]byte(nil), newHeader...), events...), id, version)
	if err != nil {
		return nil, err
	}
	if version == 2 {
		oldRows, err = migrateNativeV2Prompts(oldRows, id)
		if err != nil {
			return nil, err
		}
	}
	newRows, err := migrateV3Restart(oldRows, seeded)
	if err != nil {
		return nil, err
	}
	newRows, err = completeNativeChildCatalog(newRows, children, created)
	if err != nil {
		return nil, err
	}
	var body bytes.Buffer
	for _, event := range newRows {
		if err := encodeNativeSDKEvent(&body, event); err != nil {
			return nil, err
		}
	}
	current := &nativeSDKMigration{header: newHeader, root: root, source: source, target: target, original: raw, children: children}
	current.rows, current.origin, err = parseNativeSDKLog(append(append([]byte(nil), newHeader...), body.Bytes()...), id)
	if err != nil {
		return nil, err
	}
	if compressed {
		head, err := encodeNativeZstd(newHeader)
		if err != nil {
			return nil, err
		}
		current.physical = head
		if body.Len() != 0 {
			records, err := encodeNativeZstd(body.Bytes())
			if err != nil {
				return nil, err
			}
			current.physical = append(head, records...)
		}
	} else {
		current.physical = append(newHeader, body.Bytes()...)
	}
	return current, nil
}

func nativeGenerationHeader(path string, compressed bool) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if !compressed {
		return bufio.NewReader(file).ReadBytes('\n')
	}
	var raw []byte
	var page [8192]byte
	for {
		n, readErr := file.Read(page[:])
		raw = append(raw, page[:n]...)
		scan, err := scanNativeZstd(raw, 1)
		if err != nil {
			return nil, err
		}
		if len(scan.ends) != 0 {
			header, _, _, err := decodeNativeZstd(raw[:scan.ends[0]])
			return header, err
		}
		if readErr != nil {
			return nil, readErr
		}
		if n == 0 {
			return nil, io.ErrUnexpectedEOF
		}
	}
}

// A new V3 turn can follow an interrupted, already closed step. Insert the
// missing turn boundary at the new turn's time, then map same-log coordinates.
func migrateV3Restart(rows []sdkEventRow, seeded bool) ([]sdkEvent, error) {
	var result []sdkEvent
	mapping := []int{0}
	var activeTurn int
	var stepOpen, inputQueued, hasSeedCut bool
	bad := harness.Code("session_corrupt")
	for _, row := range rows {
		for _, event := range row.events() {
			if event.Seq != len(mapping) {
				return nil, bad
			}
			if event.nativeOpaque != nil {
				inputQueued = false
				event.Seq = len(result) + 1
				mapping = append(mapping, event.Seq)
				result = append(result, event)
				continue
			}
			var data struct {
				Turn      int               `json:"turn"`
				Target    string            `json:"target"`
				Inserted  []json.RawMessage `json:"inserted"`
				Inherited json.RawMessage   `json:"inherited"`
			}
			if json.Unmarshal(event.Data, &data) != nil {
				return nil, bad
			}
			if event.Type == "session/end-seed" && data.Inherited != nil {
				if !seeded || string(data.Inherited) != "true" {
					return nil, bad
				}
				hasSeedCut = true
			}
			if event.Type == "turn/start" && activeTurn != 0 && !stepOpen && inputQueued && data.Turn == activeTurn+1 {
				payload, _ := json.Marshal(map[string]any{"turn": activeTurn, "reason": map[string]string{"kind": "interrupted"}})
				result = append(result, sdkEvent{Seq: len(result) + 1, Time: event.Time, Type: "turn/end", Data: payload})
			}
			switch event.Type {
			case "turn/start":
				activeTurn = data.Turn
			case "turn/end":
				activeTurn = 0
			case "step/start":
				stepOpen = true
			case "step/end":
				stepOpen = false
			}
			inputQueued = event.Type == "agent/inbox/spliced" && data.Target == "next-turn" && len(data.Inserted) != 0

			seq := len(result) + 1
			current, err := remapSDKEvent(event, seq, func(v any) (int, error) {
				n, ok := v.(float64)
				if !ok || n < 1 || n >= float64(len(mapping)) || float64(int(n)) != n {
					return 0, bad
				}
				return mapping[int(n)], nil
			})
			if err != nil {
				return nil, err
			}
			current.Data, err = migrateV3MessageData(current)
			if err != nil {
				return nil, err
			}
			mapping = append(mapping, seq)
			result = append(result, current)
		}
	}
	if seeded && !hasSeedCut {
		return nil, bad
	}
	return result, nil
}

func (s *sdkTimeline) publishMigration() error {
	migration := s.migration
	if migration == nil {
		return nil
	}
	bad := harness.Code("session_io")
	raw, err := os.ReadFile(migration.source)
	if err != nil || !bytes.Equal(raw, migration.original) {
		return bad
	}
	current, err := collectNativeChildCatalog(migration.root, filepath.Dir(migration.source), s.nativeID, s.nativeZstd)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(current, migration.children) {
		return bad
	}
	if err := publishNativeGeneration(migration.target, migration.physical); err != nil {
		return bad
	}
	log, err := os.OpenFile(migration.target, os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return bad
	}
	s.log = log
	s.nativeCommitted = int64(len(migration.physical))
	s.migration = nil
	return nil
}
