package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"sync"
)

// Readers see committed state while the next write waits for disk. The queue
// covers a complete read-modify-write, including the transformation in Update.
type Domain struct {
	spec  Spec
	unit  Unit
	owner *Facility

	mu        sync.RWMutex
	state     Snapshot
	failure   error
	tail      chan struct{}
	disposing bool
	closed    bool
	closeOnce sync.Once
	closeErr  error

	sending bool
	events  []Change
}

func (d *Domain) Name() string { return d.spec.Name }
func (d *Domain) readable(table string) error {
	if d.closed {
		return ErrClosed
	}
	if d.failure != nil {
		return d.failure
	}
	if table == "" {
		if d.spec.Global == nil {
			return ErrGlobal
		}
	} else if d.state.Tables[table] == nil {
		return ErrTable
	}
	return nil
}
func (d *Domain) Get(table, key string) (Value, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if table == "" {
		return nil, ErrTable
	}
	if err := d.readable(table); err != nil {
		return nil, err
	}
	return bytes.Clone(d.state.Tables[table][key]), nil
}
func (d *Domain) Global() (Value, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if err := d.readable(""); err != nil {
		return nil, err
	}
	v := d.state.Global
	if v == nil || string(v) == "null" {
		v = d.spec.Global.Initial
	}
	return bytes.Clone(v), nil
}
func (d *Domain) Entries(table string) (map[string]Value, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if table == "" {
		return nil, ErrTable
	}
	if err := d.readable(table); err != nil {
		return nil, err
	}
	result := make(map[string]Value, len(d.state.Tables[table]))
	for k, v := range d.state.Tables[table] {
		result[k] = bytes.Clone(v)
	}
	return result, nil
}
func (d *Domain) Keys(table string) ([]string, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if table == "" {
		return nil, ErrTable
	}
	if err := d.readable(table); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(d.state.Tables[table]))
	for k := range d.state.Tables[table] {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys, nil
}
func (d *Domain) Size(table string) (int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if table == "" {
		return 0, ErrTable
	}
	if err := d.readable(table); err != nil {
		return 0, err
	}
	return len(d.state.Tables[table]), nil
}
func (d *Domain) Put(table, key string, value Value) error {
	if table == "" {
		return ErrTable
	}
	return d.write(table, func(map[string]Value) ([]Change, error) {
		return []Change{{d.Name(), table, key, "put", bytes.Clone(value)}}, nil
	})
}
func (d *Domain) SetGlobal(value Value) error {
	return d.write("", func(map[string]Value) ([]Change, error) {
		if string(bytes.TrimSpace(value)) == "null" {
			return nil, ErrInvalid
		}
		return []Change{{d.Name(), "", "", "put", bytes.Clone(value)}}, nil
	})
}

// fn runs in the write queue. It can read records and must not start another
// write or close the domain while its own update is pending.
func (d *Domain) Update(table, key string, fn func(Value) (Value, error)) (Value, error) {
	if table == "" {
		return nil, ErrTable
	}
	var result Value
	err := d.write(table, func(records map[string]Value) ([]Change, error) {
		current, ok := records[key]
		if !ok {
			return nil, ErrMissingKey
		}
		next, e := fn(bytes.Clone(current))
		if e != nil {
			return nil, e
		}
		result = bytes.Clone(next)
		return []Change{{d.Name(), table, key, "put", bytes.Clone(next)}}, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
func (d *Domain) Delete(table, key string) (bool, error) {
	n, e := d.DeleteMany(table, []string{key})
	return n == 1, e
}
func (d *Domain) DeleteMany(table string, keys []string) (int, error) {
	if table == "" {
		return 0, ErrTable
	}
	n := 0
	err := d.write(table, func(records map[string]Value) ([]Change, error) {
		seen := map[string]bool{}
		var batch []Change
		for _, key := range keys {
			if _, ok := records[key]; !ok || seen[key] {
				continue
			}
			seen[key] = true
			batch = append(batch, Change{d.Name(), table, key, "deleted", nil})
		}
		n = len(batch)
		return batch, nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

func (d *Domain) write(table string, prepare func(map[string]Value) ([]Change, error)) error {
	d.mu.Lock()
	if d.disposing {
		d.mu.Unlock()
		return ErrClosed
	}
	prev, done := d.tail, make(chan struct{})
	d.tail = done
	d.mu.Unlock()
	if prev != nil {
		<-prev
	}
	start := false
	defer func() {
		close(done)
		if start {
			d.deliver()
		}
	}()
	// This is the only writer until done is closed. Readers remain concurrent.
	if e := d.readable(table); e != nil {
		return e
	}
	batch, e := prepare(d.state.Tables[table])
	if e != nil || len(batch) == 0 {
		return e
	}
	for _, c := range batch {
		if c.Operation == "put" && !json.Valid(c.Value) {
			return ErrInvalid
		}
	}
	if e = d.unit.Apply(d.state, batch); e != nil {
		if errors.Is(e, ErrUncertain) {
			d.mu.Lock()
			d.failure = ErrUncertain
			d.mu.Unlock()
		}
		return e
	}
	d.mu.Lock()
	d.state.apply(batch)
	d.events = append(d.events, batch...)
	start = !d.sending
	d.sending = true
	d.mu.Unlock()
	return nil
}
func (s *Snapshot) apply(batch []Change) {
	for _, c := range batch {
		switch {
		case c.Table == "":
			s.Global = c.Value
		case c.Operation == "deleted":
			delete(s.Tables[c.Table], c.Key)
		default:
			s.Tables[c.Table][c.Key] = c.Value
		}
	}
}
func (d *Domain) deliver() {
	for {
		d.mu.Lock()
		if len(d.events) == 0 {
			d.sending = false
			d.events = nil
			d.mu.Unlock()
			return
		}
		c := d.events[0]
		d.events = d.events[1:]
		d.mu.Unlock()
		d.owner.notify(c)
	}
}
func (d *Domain) Close() error {
	d.closeOnce.Do(func() {
		d.mu.Lock()
		d.disposing = true
		last := d.tail
		d.mu.Unlock()
		if last != nil {
			<-last
		}
		d.closeErr = d.unit.Close()
		d.mu.Lock()
		d.closed = true
		d.mu.Unlock()
		d.owner.mu.Lock()
		delete(d.owner.reserved, d.Name())
		d.owner.mu.Unlock()
	})
	return d.closeErr
}
