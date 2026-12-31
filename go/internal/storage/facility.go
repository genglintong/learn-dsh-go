package storage

import (
	"bytes"
	"errors"
	"sync"
)

// A nil reservation belongs to an open in progress. Reserve before touching
// the medium, and undo the reservation even when parsing fails.
type Facility struct {
	store     *Store
	fallback  string
	routes    map[string]string
	mu        sync.Mutex
	reserved  map[string]*Domain
	closing   bool
	opening   sync.WaitGroup
	listeners []*listener
}
type listener struct{ fn func(Change) }

func (f *Facility) Subscribe(fn func(Change)) func() {
	l := &listener{fn}
	f.mu.Lock()
	f.listeners = append(f.listeners, l)
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		for i, x := range f.listeners {
			if x == l {
				f.listeners = append(f.listeners[:i], f.listeners[i+1:]...)
				return
			}
		}
	}
}
func (f *Facility) notify(c Change) {
	f.mu.Lock()
	listeners := append([]*listener(nil), f.listeners...)
	f.mu.Unlock()
	for _, l := range listeners {
		func() { defer func() { _ = recover() }(); event := c; event.Value = bytes.Clone(c.Value); l.fn(event) }()
	}
}
func (f *Facility) Get(name string) *Domain {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reserved[name]
}
func (f *Facility) Open(spec Spec) (d *Domain, err error) {
	if e := spec.validate(); e != nil {
		return nil, e
	}
	spec = spec.clone()
	f.mu.Lock()
	if f.closing {
		f.mu.Unlock()
		return nil, ErrClosed
	}
	if _, exists := f.reserved[spec.Name]; exists {
		f.mu.Unlock()
		return nil, ErrAlreadyOpen
	}
	f.reserved[spec.Name] = nil
	f.opening.Add(1)
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		if d != nil {
			f.reserved[spec.Name] = d
		} else {
			delete(f.reserved, spec.Name)
		}
		f.mu.Unlock()
		f.opening.Done()
	}()
	backend, ok := f.routes[spec.Name]
	if !ok {
		backend = f.fallback
	}
	b, e := f.store.Backend(backend)
	if e != nil {
		return nil, e
	}
	if b == nil {
		return nil, ErrFacet
	}
	u, e := b.Open(spec)
	if e != nil {
		return nil, e
	}
	defer func() {
		if d == nil {
			_ = u.Close()
		}
	}()
	state, e := u.Load()
	if e != nil {
		return nil, e
	}
	if e = validateLoaded(spec, &state, u); e != nil {
		return nil, e
	}
	return &Domain{spec: spec, unit: u, owner: f, state: state}, nil
}

func validateLoaded(spec Spec, state *Snapshot, u Unit) error {
	for table, validate := range spec.Tables {
		if validate == nil {
			continue
		}
		for k, v := range state.Tables[table] {
			if validate(v) {
				continue
			}
			if spec.Layout != PerRecord || !spec.BackupAndSkip {
				return ErrInvalid
			}
			if e := u.Backup(table, k); e != nil {
				return e
			}
			delete(state.Tables[table], k)
		}
	}
	if g := spec.Global; g != nil {
		if state.Global != nil && string(state.Global) != "null" && !g.Validate(state.Global) {
			return ErrInvalid
		}
	}
	return nil
}
func (f *Facility) closeAll() error {
	f.mu.Lock()
	f.closing = true
	f.mu.Unlock()
	f.opening.Wait()
	f.mu.Lock()
	var active []*Domain
	for _, d := range f.reserved {
		active = append(active, d)
	}
	f.mu.Unlock()
	var err error
	for _, d := range active {
		err = errors.Join(err, d.Close())
	}
	return err
}
