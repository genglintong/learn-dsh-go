package storage

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sync"
)

type JSONBackend struct {
	mu     sync.Mutex
	root   string
	opened map[string]*jsonUnit
	closed bool
}

func NewJSONBackend(root string) *JSONBackend {
	return &JSONBackend{root: root, opened: make(map[string]*jsonUnit)}
}
func (b *JSONBackend) Open(spec Spec) (Unit, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, ErrClosed
	}
	if e := spec.validate(); e != nil {
		return nil, e
	}
	if b.opened[spec.Name] != nil {
		return nil, ErrAlreadyOpen
	}
	if e := os.MkdirAll(b.root, 0700); e != nil {
		return nil, e
	}
	root, e := os.OpenRoot(b.root)
	if e != nil {
		return nil, e
	}
	u := &jsonUnit{root: root, spec: spec.clone(), backend: b}
	b.opened[spec.Name] = u
	return u, nil
}
func (b *JSONBackend) Close() error {
	b.mu.Lock()
	b.closed = true
	units := maps.Clone(b.opened)
	b.mu.Unlock()
	var e error
	for _, u := range units {
		e = errors.Join(e, u.Close())
	}
	return e
}

type jsonUnit struct {
	mu      sync.Mutex
	backend *JSONBackend
	root    *os.Root
	spec    Spec
	failure error
}

func (u *jsonUnit) Close() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.root == nil {
		return nil
	}
	e := u.root.Close()
	u.root = nil
	u.failure = ErrClosed
	u.backend.mu.Lock()
	delete(u.backend.opened, u.spec.Name)
	u.backend.mu.Unlock()
	return e
}
func (s Spec) empty() Snapshot {
	out := Snapshot{Tables: map[string]map[string]Value{}}
	for name := range s.Tables {
		out.Tables[name] = map[string]Value{}
	}
	return out
}
func (u *jsonUnit) Load() (Snapshot, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.failure != nil {
		return Snapshot{}, u.failure
	}
	if u.spec.Layout == PerRecord {
		return u.loadRecords()
	}
	return u.loadSingle()
}
func (u *jsonUnit) Apply(before Snapshot, batch []Change) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.failure != nil {
		return u.failure
	}
	if len(batch) == 0 {
		return nil
	}
	first := batch[0]
	if first.Table == "" {
		if u.spec.Global == nil {
			return ErrGlobal
		}
	} else if _, ok := u.spec.Tables[first.Table]; !ok {
		return ErrTable
	}
	for _, c := range batch {
		if c.Domain != u.spec.Name || c.Table != first.Table || c.Operation != first.Operation {
			return ErrMalformed
		}
		if c.Operation == "put" && len(batch) == 1 && json.Valid(c.Value) {
			continue
		}
		if c.Operation != "deleted" || c.Table == "" {
			return ErrMalformed
		}
	}
	var err error
	if u.spec.Layout == PerRecord {
		err = u.applyRecords(batch)
	} else {
		err = u.applySingle(before, batch)
	}
	if errors.Is(err, ErrUncertain) {
		u.failure = ErrUncertain
	}
	return err
}

type header struct {
	Name    string `json:"name"`
	Version *int   `json:"version"`
}
type singleDocument struct {
	Unit   header           `json:"unit"`
	Global Value            `json:"global"`
	Tables map[string]Value `json:"tables"`
}

func (u *jsonUnit) loadSingle() (Snapshot, error) {
	state := u.spec.empty()
	data, e := u.read(u.spec.Name + ".json")
	if errors.Is(e, fs.ErrNotExist) {
		return state, nil
	}
	if e != nil {
		return Snapshot{}, e
	}
	var doc singleDocument
	if json.Unmarshal(data, &doc) != nil || doc.Unit.Name != u.spec.Name || doc.Unit.Version == nil {
		return Snapshot{}, ErrMalformed
	}
	if !u.spec.accepts(*doc.Unit.Version) {
		return Snapshot{}, ErrVersion
	}
	if doc.Tables == nil {
		return Snapshot{}, ErrMalformed
	}
	state.Global = doc.Global
	for t := range u.spec.Tables {
		raw, ok := doc.Tables[t]
		if !ok {
			continue
		}
		var records map[string]Value
		if json.Unmarshal(raw, &records) != nil || records == nil {
			return Snapshot{}, ErrMalformed
		}
		state.Tables[t] = records
	}
	return state, nil
}

func (u *jsonUnit) applySingle(before Snapshot, batch []Change) error {
	after := before
	if table := batch[0].Table; table != "" {
		after.Tables = maps.Clone(before.Tables)
		after.Tables[table] = maps.Clone(before.Tables[table])
	}
	after.apply(batch)
	doc := struct {
		Unit header `json:"unit"`
		Snapshot
	}{header{u.spec.Name, &u.spec.Version}, after}
	return u.publish(u.spec.Name+".json", doc)
}

func (u *jsonUnit) read(path string) ([]byte, error) {
	st, e := u.root.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() {
		return nil, ErrMalformed
	}
	return u.root.ReadFile(path)
}
func (u *jsonUnit) ensure(dir string) error {
	if dir == "." {
		return nil
	}
	if err := u.ensure(filepath.Dir(dir)); err != nil {
		return err
	}
	if e := u.root.Mkdir(dir, 0700); e != nil && !errors.Is(e, fs.ErrExist) {
		return e
	}
	info, e := u.root.Lstat(dir)
	if e != nil {
		return e
	}
	if !info.IsDir() {
		return ErrMalformed
	}
	return nil
}
