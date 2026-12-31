package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"dsh-lesson/harness"
)

type nativeChildCatalog struct {
	Version int     `json:"version"`
	ID      string  `json:"childId"`
	Created int64   `json:"childCreatedAt"`
	Mode    string  `json:"mode"`
	Label   *string `json:"label,omitempty"`
}

type nativeChildWitness struct {
	path   string
	digest [32]byte
	fact   nativeChildCatalog
}

type nativeChildHeader struct {
	Type    string `json:"type"`
	Version int    `json:"version"`
	ID      string `json:"id"`
	Origin  string `json:"origin"`
	Parent  string `json:"parentSession"`
	Created int64  `json:"createdAt"`
	Seeded  bool   `json:"isSeeded"`
}

func collectNativeChildCatalog(root, sourceDir, parentID string, compressed bool) ([]nativeChildWitness, error) {
	type child struct {
		path    string
		version int
		header  nativeChildHeader
	}
	children := map[string]child{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		directory := filepath.Dir(path)
		if entry.IsDir() || !entry.Type().IsRegular() || directory == sourceDir ||
			strings.HasSuffix(entry.Name(), ".zstd") != compressed {
			return nil
		}
		parts := nativeLogName.FindStringSubmatch(entry.Name())
		if parts == nil {
			return nil
		}
		headerLine, err := nativeGenerationHeader(path, compressed)
		if err != nil {
			return nil
		}
		var header nativeChildHeader
		if json.Unmarshal(headerLine, &header) != nil || header.Type != "session" || header.Origin != "subagent" || header.Parent != parentID {
			return nil
		}
		if header.ID == "" || header.Created < 0 || header.Created > 9_007_199_254_740_991 {
			return harness.Code("session_corrupt")
		}
		version, err := strconv.Atoi(parts[1])
		if parts[1] != "" && err != nil {
			return harness.Code("session_format_unsupported")
		}
		if previous, found := children[header.ID]; found {
			if previous.version == version {
				return harness.Code("session_format_unsupported")
			}
			if previous.version > version {
				return nil
			}
		}
		children[header.ID] = child{path, version, header}
		return nil
	})
	if err != nil {
		if err == harness.Code("session_format_unsupported") || err == harness.Code("session_corrupt") {
			return nil, err
		}
		return nil, harness.Code("session_io")
	}
	witnesses := make([]nativeChildWitness, 0, len(children))
	for _, child := range children {
		bytes, err := os.ReadFile(child.path)
		if err != nil {
			return nil, harness.Code("session_io")
		}
		fact, err := nativeCatalogFromChild(child.header, child.version, bytes, compressed)
		if err != nil {
			return nil, err
		}
		witnesses = append(witnesses, nativeChildWitness{child.path, sha256.Sum256(bytes), fact})
	}
	slices.SortFunc(witnesses, func(left, right nativeChildWitness) int {
		if left.fact.Created < right.fact.Created {
			return -1
		}
		if left.fact.Created > right.fact.Created {
			return 1
		}
		// Match the released UTF-16 ordering used for tied child identities.
		return slices.Compare(utf16.Encode([]rune(left.fact.ID)), utf16.Encode([]rune(right.fact.ID)))
	})
	return witnesses, nil
}

func nativeCatalogFromChild(expected nativeChildHeader, version int, input []byte, compressed bool) (nativeChildCatalog, error) {
	fact := nativeChildCatalog{Version: 1, ID: expected.ID, Created: expected.Created, Mode: "unknown"}
	plain, err := nativeHistoricalPlaintext(input, compressed)
	if err != nil {
		return fact, nil
	}
	first, lines, ok := bytes.Cut(plain, []byte{'\n'})
	var current nativeChildHeader
	if !ok || json.Unmarshal(first, &current) != nil || current != expected {
		return fact, harness.Code("session_io")
	}
	if version < 3 || version > 4 || current.Version != version {
		return fact, nil
	}
	var descriptor json.RawMessage
	count, seq := 0, 0
	var cut bool
	for len(lines) > 0 {
		line, rest, _ := bytes.Cut(lines, []byte{'\n'})
		lines = rest
		var row struct {
			Seq  *int            `json:"seq"`
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(line, &row) != nil || row.Seq == nil || *row.Seq != seq || row.Type == "" || row.Data == nil {
			return fact, nil
		}
		seq++
		if row.Type == "subagent/descriptor" {
			descriptor = row.Data
			count++
		}
		if row.Type == "session/end-seed" {
			var mark struct{ Inherited bool }
			if json.Unmarshal(row.Data, &mark) != nil {
				return fact, nil
			}
			if mark.Inherited {
				cut, count, descriptor = true, 0, nil
			}
		}
	}
	if count != 1 || current.Seeded != cut {
		return fact, nil
	}
	var fields nativeV3Object
	var data struct {
		Version  int     `json:"version"`
		Provider *string `json:"provider"`
		Mode     string  `json:"mode"`
		Label    *string `json:"label"`
	}
	if json.Unmarshal(descriptor, &data) != nil || json.Unmarshal(descriptor, &fields) != nil ||
		data.Version < 1 || data.Version > 3 || fields["label"] != nil && data.Label == nil {
		return fact, nil
	}
	if data.Version == 1 {
		data.Mode = "continuable"
	}
	if data.Provider == nil || data.Mode != "continuable" && data.Mode != "one-shot" ||
		data.Mode == "continuable" && data.Label == nil {
		return fact, nil
	}
	fact.Version, fact.Mode, fact.Label = 0, data.Mode, data.Label
	return fact, nil
}

func completeNativeChildCatalog(events []sdkEvent, witnesses []nativeChildWitness, created int64) ([]sdkEvent, error) {
	owned := map[string]nativeChildCatalog{}
	start := 0
	for i, event := range events {
		if event.Type == "session/end-seed" {
			var mark struct{ Inherited bool }
			if json.Unmarshal(event.Data, &mark) == nil && mark.Inherited {
				start = i + 1
			}
		}
	}
	for _, event := range events[start:] {
		if event.Type != "subagent/catalog" {
			continue
		}
		var fact nativeChildCatalog
		var fields nativeV3Object
		if json.Unmarshal(event.Data, &fact) != nil || json.Unmarshal(event.Data, &fields) != nil {
			return nil, harness.Code("session_corrupt")
		}
		_, validVersion := legacyV1Coordinate(fields["version"])
		_, validCreated := legacyV1Coordinate(fields["childCreatedAt"])
		if !validVersion || !validCreated || fact.ID == "" || fields["label"] != nil && fact.Label == nil ||
			fact.Version < 0 || fact.Version > 2 || (fact.Version == 2) != (fact.Mode == "external") ||
			fact.Mode == "unknown" && fact.Version == 0 || fact.Mode == "continuable" && fact.Label == nil ||
			fact.Mode != "unknown" && fact.Mode != "continuable" && fact.Mode != "one-shot" && fact.Mode != "external" {
			return nil, harness.Code("session_corrupt")
		}
		if _, duplicate := owned[fact.ID]; duplicate {
			return nil, harness.Code("session_format_unsupported")
		}
		owned[fact.ID] = fact
	}
	if len(events) > 0 {
		created = events[len(events)-1].Time
	}
	for _, witness := range witnesses {
		fact := witness.fact
		if before, exists := owned[fact.ID]; exists {
			sameLabel := before.Label == nil && fact.Label == nil ||
				before.Label != nil && fact.Label != nil && *before.Label == *fact.Label
			if before.Created != fact.Created || fact.Version == 0 && (before.Mode != fact.Mode || !sameLabel) {
				return nil, harness.Code("session_format_unsupported")
			}
			continue
		}
		data, _ := json.Marshal(fact)
		events = append(events, sdkEvent{Type: "subagent/catalog", Seq: len(events) + 1, Time: created, Data: data})
	}
	return events, nil
}
