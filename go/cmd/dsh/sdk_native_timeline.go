package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/filelock"
	"dsh-lesson/internal/nativev4"
)

var nativeLogName = regexp.MustCompile(`^session(?:\.v([1-9][0-9]*))?\.jsonl(?:\.zstd)?$`)

func validateNativeEncoding(root string, compressed bool) error {
	directories := func(path string) ([]os.DirEntry, error) {
		entries, err := os.ReadDir(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, harness.Code("session_io")
		}
		return entries, nil
	}
	projects, err := directories(root)
	if err != nil {
		return err
	}
	for _, project := range projects {
		if !project.IsDir() {
			continue
		}
		path := filepath.Join(root, project.Name())
		sessions, err := directories(path)
		if err != nil {
			return err
		}
		for _, session := range sessions {
			if !session.IsDir() {
				if session.Type().IsRegular() && (strings.HasSuffix(session.Name(), ".jsonl") || strings.HasSuffix(session.Name(), ".jsonl.zstd")) {
					return harness.Code("session_format_unsupported")
				}
				continue
			}
			artifacts, err := directories(filepath.Join(path, session.Name()))
			if err != nil {
				return err
			}
			for _, artifact := range artifacts {
				if nativeLogName.MatchString(artifact.Name()) && strings.HasSuffix(artifact.Name(), ".zstd") != compressed {
					return harness.Code("session_format_unsupported")
				}
			}
		}
	}
	return nil
}

func findNativeSDKLog(root, id string, compressed bool) (string, error) {
	if root == "" {
		return "", nil
	}
	projects, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", harness.Code("session_io")
	}
	var selected string
	var latest int
	for _, project := range projects {
		if !project.IsDir() {
			continue
		}
		directory := filepath.Join(root, project.Name(), encodeNativeSegment(id))
		info, err := os.Lstat(directory)
		if errors.Is(err, os.ErrNotExist) || err == nil && !info.IsDir() {
			continue
		}
		if err != nil {
			return "", harness.Code("session_io")
		}
		files, err := os.ReadDir(directory)
		if err != nil {
			return "", harness.Code("session_io")
		}
		var candidate string
		version := -1
		for _, file := range files {
			parts := nativeLogName.FindStringSubmatch(file.Name())
			if parts == nil || !file.Type().IsRegular() {
				continue
			}
			if strings.HasSuffix(file.Name(), ".zstd") != compressed {
				return "", harness.Code("session_format_unsupported")
			}
			generation, err := strconv.Atoi(parts[1])
			if err != nil && parts[1] != "" {
				return "", harness.Code("session_format_unsupported")
			}
			if generation >= version {
				version, candidate = generation, filepath.Join(directory, file.Name())
			}
		}
		if candidate == "" {
			continue
		}
		if selected != "" {
			return "", harness.Code("session_corrupt")
		}
		selected, latest = candidate, version
	}
	if selected != "" && latest > 4 {
		return "", harness.Code("session_format_unsupported")
	}
	return selected, nil
}

func openNativeSDKTimeline(root, path, id string, compressed bool) (*sdkTimeline, error) {
	release, err := nativeSDKLease(filepath.Join(filepath.Dir(path), "session.lock"))
	if errors.Is(err, filelock.ErrBusy) {
		return nil, harness.Code("session_already_open")
	}
	if err != nil {
		return nil, harness.Code("session_io")
	}
	timeline := &sdkTimeline{release: release, native: true, nativeID: id, nativeZstd: compressed}
	current := filepath.Join(filepath.Dir(path), nativeSessionFilename(compressed))
	if path != current {
		if info, err := os.Lstat(current); errors.Is(err, os.ErrNotExist) {
			migration, err := prepareNativeMigration(root, path, current, id, compressed)
			if err != nil {
				release()
				return nil, err
			}
			timeline.migration = migration
			return timeline, nil
		} else if err != nil || !info.Mode().IsRegular() {
			release()
			return nil, harness.Code("session_io")
		}
	}
	log, err := os.OpenFile(current, os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		release()
		return nil, harness.Code("session_io")
	}
	timeline.log = log
	return timeline, nil
}

func parseNativeSDKLog(data []byte, id string) ([]sdkEventRow, string, error) {
	return parseNativeSDKGeneration(data, id, 4)
}

func parseNativeSDKGeneration(data []byte, id string, version int) ([]sdkEventRow, string, error) {
	return parseNativeGenerationFor(data, id, version, "", 0)
}

// Only an existing parent catalog entry authorizes a child read. Check the
// header again under the writer lease, before appending any repair event.
func parseNativeGenerationFor(data []byte, id string, version int, parent string, created int64) ([]sdkEventRow, string, error) {
	return parseNativeGenerationAtDepth(data, id, version, parent, created, 1)
}

func parseNativeGenerationAtDepth(data []byte, id string, version int, parent string, created int64, depth int) ([]sdkEventRow, string, error) {
	headerLine, rest, ok := bytes.Cut(data, []byte{'\n'})
	var header struct {
		Type    string `json:"type"`
		ID      string `json:"id"`
		CWD     string `json:"cwd"`
		Version int    `json:"version"`
		Created int64  `json:"createdAt"`
		Origin  string `json:"origin"`
		Parent  string `json:"parentSession"`
		Depth   int    `json:"delegationDepth"`
		Seeded  bool   `json:"isSeeded"`
	}
	bad := harness.Code("session_corrupt")
	if !ok || json.Unmarshal(headerLine, &header) != nil || header.Type != "session" ||
		header.ID != id || header.Version != 4 || header.Created <= 0 || !validSDKDirectory(header.CWD) {
		return nil, "", bad
	}
	if parent != "" {
		if version != 4 || header.Origin != "subagent" || header.Parent != parent || header.Created != created || header.Depth != depth {
			return nil, "", bad
		}
	} else if header.Origin == "subagent" {
		return nil, "", harness.Code("session_format_unsupported")
	}
	var rows []sdkEventRow
	for len(rest) > 0 {
		line, remaining, _ := bytes.Cut(rest, []byte{'\n'})
		rest = remaining
		var entry struct {
			sdkEvent
			Ordinal   *int              `json:"seq"`
			Sources   []json.RawMessage `json:"sourceEventSeqs"`
			Extension json.RawMessage   `json:"ignorable"`
			Operation json.RawMessage   `json:"surfaceOp"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.Ordinal == nil || *entry.Ordinal != len(rows) ||
			entry.Time <= 0 || entry.Type == "" || !json.Valid(entry.Data) ||
			len(entry.Extension) != 0 && !bytes.Equal(entry.Extension, []byte("true")) {
			return nil, "", bad
		}
		entry.Ignorable = len(entry.Extension) != 0
		if version == 2 && !supportsNativeV2(entry.Type) {
			return nil, "", harness.Code("session_format_unsupported")
		}
		known := nativev4.Known(entry.Type, version < 4)
		if !known {
			if !entry.Ignorable {
				return nil, "", harness.Code("session_format_unsupported")
			}
			if version == 3 {
				entry.Type = "plugin:" + entry.Type
			}
		} else if entry.Data[0] != '{' ||
			len(entry.Operation) != 0 && json.Unmarshal(entry.Operation, &entry.SurfaceOp) != nil {
			return nil, "", bad
		}
		if version == 2 {
			if canPriceSurfaceEvent(entry.Type) != (entry.SurfaceOp != nil) ||
				entry.SurfaceOp == nil && entry.Sources != nil {
				return nil, "", bad
			}
			switch operation := entry.SurfaceOp.(type) {
			case nil:
			case string:
				if operation != "append" {
					return nil, "", bad
				}
			case map[string]any:
				if len(operation) != 3 || operation["op"] != "replace" || operation["start"] == nil || operation["end"] == nil {
					return nil, "", bad
				}
				entry.SurfaceOp = map[string]any{"op": "replace", "startSeq": operation["start"], "endSeq": operation["end"]}
			default:
				return nil, "", bad
			}
		}
		entry.Seq = *entry.Ordinal
		for _, source := range entry.Sources {
			var singleton int
			if source[0] != '[' {
				if json.Unmarshal(source, &singleton) != nil || bytes.Equal(source, []byte("null")) || singleton < 0 || singleton >= entry.Seq {
					return nil, "", bad
				}
				entry.SourceEventSeqs = append(entry.SourceEventSeqs, singleton)
				continue
			}
			var span []int
			if json.Unmarshal(source, &span) != nil || len(span) != 2 || span[0] < 0 || span[1] < span[0] ||
				span[1] >= entry.Seq || span[1]-span[0]+1 > entry.Seq-len(entry.SourceEventSeqs) {
				return nil, "", bad
			}
			for seq := span[0]; seq <= span[1]; seq++ {
				entry.SourceEventSeqs = append(entry.SourceEventSeqs, seq)
			}
		}
		if !known {
			entry.nativeOpaque = &sdkOpaqueEvent{entry.Data, entry.Operation, entry.SourceEventSeqs}
			entry.Data = json.RawMessage("{}")
			entry.SourceEventSeqs = nil
		}
		if version == 4 && entry.Type == "developer/message" && len(rows) > 0 &&
			rows[len(rows)-1].Event.Type == "request/header" {
			// Earlier course writers stored this one reference in the internal coordinate system.
			var data map[string]json.RawMessage
			var headerSeq *int
			if json.Unmarshal(entry.Data, &data) == nil && json.Unmarshal(data["headerSeq"], &headerSeq) == nil &&
				headerSeq != nil && *headerSeq == entry.Seq {
				data["headerSeq"], _ = json.Marshal(entry.Seq - 1)
				entry.Data, _ = json.Marshal(data)
			}
		}
		event, err := offsetSDKEvent(entry.sdkEvent, 1)
		if err != nil {
			return nil, "", err
		}
		rows = append(rows, sdkEventRow{Event: event})
	}
	if parent != "" && (descriptorPosition(rows) > 0) != header.Seeded {
		return nil, "", bad
	}
	// A native checkpoint is recorded as consecutive physical events. The
	// projections expect the summary and replacement to form one logical row.
	var grouped []sdkEventRow
	for i := 0; i < len(rows); i++ {
		row := rows[i]
		following := 0
		switch row.Event.Type {
		case "compaction/summary":
			following = 2
		case "compaction/prune":
			following = 1
		}
		if i+following >= len(rows) {
			return nil, "", bad
		}
		for j := 0; j < following; j++ {
			i++
			row.AfterUser = append(row.AfterUser, rows[i].Event)
		}
		grouped = append(grouped, row)
	}
	return grouped, header.CWD, nil
}

// In-memory projections use zero as the absence sentinel. Native V4 uses
// zero as the first event coordinate. Shift only same-log references.
func offsetSDKEvent(event sdkEvent, offset int) (sdkEvent, error) {
	bad := harness.Code("session_corrupt")
	lower := max(0, -offset)
	ref := func(v any) (int, error) {
		n, ok := v.(float64)
		if !ok || n < float64(lower) || n >= float64(event.Seq) || float64(int(n)) != n {
			return 0, bad
		}
		return int(n) + offset, nil
	}
	return remapSDKEvent(event, event.Seq+offset, ref)
}

func remapSDKEvent(event sdkEvent, newSeq int, ref func(any) (int, error)) (sdkEvent, error) {
	if event.nativeOpaque != nil {
		event.Seq = newSeq
		return event, nil
	}
	bad := harness.Code("session_corrupt")
	shift := func(data map[string]any, key string) error {
		n, err := ref(data[key])
		if err == nil {
			data[key] = float64(n)
		}
		return err
	}
	shiftList := func(data map[string]any, key string) error {
		items, ok := data[key].([]any)
		if !ok {
			return bad
		}
		for i, v := range items {
			n, err := ref(v)
			if err != nil {
				return err
			}
			items[i] = n
		}
		return nil
	}
	if len(event.SourceEventSeqs) > 0 {
		sources := make([]int, len(event.SourceEventSeqs))
		seen := make(map[int]bool, len(sources))
		for i, seq := range event.SourceEventSeqs {
			n, err := ref(float64(seq))
			if err != nil || seen[n] {
				return sdkEvent{}, bad
			}
			seen[n], sources[i] = true, n
		}
		event.SourceEventSeqs = sources
	}
	if span, ok := event.SurfaceOp.(map[string]any); ok {
		changed := map[string]any{"op": span["op"], "startSeq": span["startSeq"], "endSeq": span["endSeq"]}
		// Values constructed by the Go runtime become fractional-capable JSON
		// numbers in the envelope, like the values decoded from disk.
		for _, key := range []string{"startSeq", "endSeq"} {
			if n, ok := changed[key].(int); ok {
				changed[key] = float64(n)
			}
			if err := shift(changed, key); err != nil {
				return sdkEvent{}, err
			}
		}
		event.SurfaceOp = changed
	} else if span, ok := event.SurfaceOp.(sdkReplace); ok {
		start, err := ref(float64(span.Start))
		end, endErr := ref(float64(span.End))
		if err != nil || endErr != nil {
			return sdkEvent{}, bad
		}
		event.SurfaceOp = sdkReplace{Op: span.Op, Start: start, End: end}
	}
	var adjust func(map[string]any) error
	switch event.Type {
	case "command/done":
		adjust = func(data map[string]any) error {
			if _, ok := data["sourceEventSeq"]; ok {
				return shift(data, "sourceEventSeq")
			}
			return nil
		}
	case "session/title", "session/title-llm-request":
		adjust = func(data map[string]any) error { return shiftList(data, "messageSeqs") }
	case "developer/message":
		adjust = func(data map[string]any) error {
			if _, ok := data["headerSeq"]; ok {
				return shift(data, "headerSeq")
			}
			return nil
		}
	case "compaction/summary", "compaction/prune":
		adjust = func(data map[string]any) error {
			span, _ := data["shadowedRange"].(map[string]any)
			if shift(span, "start") != nil || shift(span, "end") != nil {
				return bad
			}
			return shiftList(data, "shadowedSeqs")
		}
	case "image/offload":
		adjust = func(data map[string]any) error {
			targets, ok := data["targets"].([]any)
			if !ok {
				return bad
			}
			for _, value := range targets {
				target, _ := value.(map[string]any)
				if err := shift(target, "seq"); err != nil {
					return err
				}
			}
			return nil
		}
	}
	if adjust != nil {
		var data map[string]any
		if json.Unmarshal(event.Data, &data) != nil || adjust(data) != nil {
			return sdkEvent{}, bad
		}
		event.Data, _ = json.Marshal(data)
	}
	event.Seq = newSeq
	return event, nil
}

func (s *sdkTimeline) appendNative(row sdkEventRow) error {
	var output bytes.Buffer
	for _, event := range row.events() {
		if err := encodeNativeSDKEvent(&output, event); err != nil {
			return err
		}
	}
	if s.log == nil {
		if s.nativeRejected != nil {
			return s.nativeRejected
		}
		err := s.materializeNative(output.Bytes())
		var conflict nativeCreationConflict
		if errors.As(err, &conflict) {
			s.nativeRejected = err
		}
		return err
	}
	if s.nativeTail {
		if s.log.Truncate(s.nativeCommitted) != nil || s.log.Sync() != nil {
			return harness.Code("session_io")
		}
		s.nativeTail = false
	}
	if len(s.nativeRecovered) != 0 {
		if err := s.writeNativeBatch(s.nativeRecovered); err != nil {
			return err
		}
		s.nativeRecovered = nil
	}
	return s.writeNativeBatch(output.Bytes())
}

func (s *sdkTimeline) writeNativeBatch(data []byte) error {
	if s.nativeZstd {
		var err error
		data, err = encodeNativeZstd(data)
		if err != nil {
			return err
		}
	}
	n, err := s.log.Write(data)
	if err != nil || n != len(data) || s.log.Sync() != nil {
		_ = s.log.Truncate(s.nativeCommitted)
		_ = s.log.Sync()
		return harness.Code("session_io")
	}
	s.nativeCommitted += int64(n)
	return nil
}

func encodeNativeSDKEvent(output *bytes.Buffer, event sdkEvent) error {
	wire, err := offsetSDKEvent(event, -1)
	if err != nil {
		return err
	}
	if opaque := wire.nativeOpaque; opaque != nil {
		wire.Data = opaque.data
		wire.SourceEventSeqs = opaque.sources
		if opaque.surface != nil {
			wire.SurfaceOp = opaque.surface
		}
	}
	if json.NewEncoder(output).Encode(wire) != nil {
		return harness.Code("session_io")
	}
	return nil
}
