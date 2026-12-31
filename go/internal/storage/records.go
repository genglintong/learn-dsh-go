package storage

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
)

type recordDocument struct {
	Version *int  `json:"version"`
	Record  Value `json:"record"`
}

func (u *jsonUnit) record(path string) Value {
	data, e := u.read(path)
	var doc recordDocument
	if e != nil || json.Unmarshal(data, &doc) != nil || doc.Version == nil || !u.spec.accepts(*doc.Version) {
		return nil
	}
	return doc.Record
}

func (u *jsonUnit) loadRecords() (Snapshot, error) {
	state := u.spec.empty()
	root := u.spec.Name
	current := false
	st, e := u.root.Lstat(root)
	if e != nil && !errors.Is(e, fs.ErrNotExist) {
		return Snapshot{}, e
	}
	if st != nil {
		if !st.IsDir() {
			return Snapshot{}, ErrMalformed
		}
		if u.spec.Global != nil {
			path := filepath.Join(root, "global.json")
			if _, e = u.root.Lstat(path); e == nil {
				current = true
				state.Global = u.record(path)
			} else if !errors.Is(e, fs.ErrNotExist) {
				return Snapshot{}, e
			}
		}
		for name, records := range state.Tables {
			dir := filepath.Join(root, name)
			st, e := u.root.Lstat(dir)
			if errors.Is(e, fs.ErrNotExist) {
				continue
			}
			if e != nil {
				return Snapshot{}, e
			}
			if !st.IsDir() {
				return Snapshot{}, ErrMalformed
			}
			current = true
			entries, e := fs.ReadDir(u.root.FS(), filepath.ToSlash(dir))
			if e != nil {
				return Snapshot{}, e
			}
			for _, entry := range entries {
				key, ok := strings.CutSuffix(entry.Name(), ".json")
				if !ok || !recordKey.MatchString(key) || !entry.Type().IsRegular() {
					continue
				}
				if v := u.record(filepath.Join(dir, entry.Name())); v != nil {
					records[key] = v
				}
			}
		}
	}
	if current {
		return state, nil
	}
	return u.bootstrap(state)
}

// A known table directory, even if empty, has priority over the old file.
// The old layout only seeds table rows. The global slot keeps its default.
func (u *jsonUnit) bootstrap(empty Snapshot) (Snapshot, error) {
	old, e := u.loadSingle()
	if errors.Is(e, ErrVersion) || errors.Is(e, ErrMalformed) {
		return empty, nil
	}
	if e != nil {
		return Snapshot{}, e
	}
	for _, records := range old.Tables {
		for key := range records {
			if !recordKey.MatchString(key) {
				return Snapshot{}, ErrKey
			}
		}
	}
	for name, records := range old.Tables {
		for key, v := range records {
			if e = u.publish(filepath.Join(u.spec.Name, name, key+".json"), recordDocument{&u.spec.Version, v}); e != nil {
				return Snapshot{}, e
			}
		}
	}
	old.Global = nil
	return old, nil
}

func (u *jsonUnit) applyRecords(batch []Change) error {
	first := batch[0]
	path := filepath.Join(u.spec.Name, "global.json")
	if first.Table != "" {
		for _, c := range batch {
			if !recordKey.MatchString(c.Key) {
				return ErrKey
			}
		}
		dir := filepath.Join(u.spec.Name, first.Table)
		if first.Operation == "deleted" {
			return u.remove(dir, batch)
		}
		path = filepath.Join(dir, first.Key+".json")
	}
	return u.publish(path, recordDocument{&u.spec.Version, first.Value})
}
