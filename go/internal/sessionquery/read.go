package sessionquery

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
)

func decode(b []byte, out any) error {
	if !utf8.Valid(b) {
		return corrupt
	}
	reader := json.NewDecoder(bytes.NewReader(b))
	reader.UseNumber()
	if reader.Decode(out) != nil || reader.Decode(new(any)) != io.EOF {
		return corrupt
	}
	return nil
}
func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func physicalID(id string) string {
	if id == "." || id == ".." {
		return strings.Repeat("~002E", len(id))
	}
	var name strings.Builder
	for _, r := range utf16.Encode([]rune(id)) {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' {
			name.WriteByte(byte(r))
		} else {
			fmt.Fprintf(&name, "~%04X", r)
		}
	}
	return name.String()
}
func compatible(a, b Object) bool {
	for _, k := range []string{"id", "createdAt", "cwd", "parentSession", "isSeeded", "delegationDepth"} {
		if k == "delegationDepth" {
			if max(0, integer(a[k])) != max(0, integer(b[k])) {
				return false
			}
			continue
		}
		if fmt.Sprint(a[k]) != fmt.Sprint(b[k]) {
			return false
		}
	}
	return true
}
func validHeader(h Object) bool {
	_, ok := h["isSeeded"].(bool)
	return str(h["id"]) != "" && integer(h["version"]) == 4 && integer(h["createdAt"]) >= 0 && ok
}
func fromLive(p Object) (*Snapshot, error) {
	h := object(p["header"])
	if !validHeader(h) || array(p["events"]) == nil {
		return nil, corrupt
	}
	data, _ := json.Marshal(p)
	e := &Snapshot{Header: h, Events: []Object{}, Live: true, Revision: digest(data)}
	for _, raw := range array(p["events"]) {
		e.Events = append(e.Events, object(raw))
	}
	if _, err := Recover(e.Events, false); err != nil {
		return nil, err
	}
	if _, err := e.project(); err != nil {
		return nil, err
	}
	return e, nil
}
func parseLog(raw []byte, compressed bool) (*Snapshot, error) {
	if compressed {
		reader, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(512<<20))
		if err != nil {
			return nil, corrupt
		}
		defer reader.Close()
		raw, err = reader.DecodeAll(raw, nil)
		if err != nil && err != io.ErrUnexpectedEOF {
			return nil, corrupt
		}
	}
	raw = raw[:bytes.LastIndexByte(raw, '\n')+1]
	first, body, ok := bytes.Cut(raw, []byte{'\n'})
	var h Object
	if !ok || decode(first, &h) != nil || h["type"] != "session" || !validHeader(h) {
		return nil, corrupt
	}
	delete(h, "type")
	e := &Snapshot{Header: h, Events: []Object{}, Persisted: true, Revision: digest(raw)}
	gap := false
	for len(body) > 0 {
		var row []byte
		row, body, _ = bytes.Cut(body, []byte{'\n'})
		var item Object
		if decode(row, &item) != nil || integer(item["seq"]) != len(e.Events) || str(item["type"]) == "" || integer(item["time"]) < 0 || object(item["data"]) == nil {
			gap = true
		}
		if gap {
			if item["type"] == "turn/end" {
				e.Err = corrupt
				break
			}
			continue
		}
		if item["type"] == "session/end-seed" && object(item["data"])["inherited"] == true {
			e.Inherited = len(e.Events)
		}
		e.Events = append(e.Events, item)
	}
	if e.Err == nil {
		e.committed = len(e.Events)
		e.Events, e.Err = Recover(e.Events, true)
	}
	return e, nil
}

// Resolution starts from enumerated directories, never a path supplied by a
// search term. Read through an os.Root. Ignore links and incomplete tail rows.
func (s *Service) read(ctx context.Context, target string, batch map[string]bool) (Corpus, error) {
	c := Corpus{}
	for id, live := range s.live {
		if (target == "" || id == target) && (batch == nil || batch[id]) {
			view := *live
			c[id] = &view
		}
	}
	if s.config.Root == "" || target != "" && c[target] != nil || batch != nil && len(c) == len(batch) {
		return c, nil
	}
	root, err := os.OpenRoot(s.config.Root)
	if err != nil {
		return nil, Failure("PERSISTENCE_FAILED")
	}
	defer root.Close()
	dirs, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, Failure("PERSISTENCE_FAILED")
	}
	compressed := s.config.Compression == "zstd"
	name := "session.v4.jsonl"
	if compressed {
		name += ".zstd"
	}
	wanted := map[string]string{}
	for id := range batch {
		if c[id] == nil {
			wanted[physicalID(id)] = id
		}
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		sessions, err := fs.ReadDir(root.FS(), d.Name())
		if err != nil {
			return nil, Failure("PERSISTENCE_FAILED")
		}
		for _, item := range sessions {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			id, selected := wanted[item.Name()]
			if !item.IsDir() || target != "" && item.Name() != physicalID(target) || batch != nil && !selected {
				continue
			}
			path := filepath.Join(d.Name(), item.Name(), name)
			info, err := root.Lstat(path)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, Failure("PERSISTENCE_FAILED")
			}
			if !info.Mode().IsRegular() {
				continue
			}
			data, err := root.ReadFile(path)
			if err != nil {
				return nil, Failure("PERSISTENCE_FAILED")
			}
			found, err := parseLog(data, compressed)
			if err != nil || physicalID(found.ID()) != item.Name() {
				if batch != nil {
					c[id] = &Snapshot{Err: corrupt}
				}
				if target != "" {
					return nil, corrupt
				}
				continue
			}
			found.path = filepath.Join(s.config.Root, path)
			old := c[found.ID()]
			if old != nil {
				if old.Persisted || !compatible(old.Header, found.Header) {
					if batch != nil {
						old.Err = Failure("SOURCE_CONFLICT")
						continue
					}
					return nil, Failure("SOURCE_CONFLICT")
				}
				old.Persisted = true
			} else {
				c[found.ID()] = found
			}
		}
	}
	return c, nil
}
