package credentials

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sync"
)

const Grant = "grant"

var ErrClosed = errors.New("CLOSED")

// Records live only for the lifetime of the host. API-key records refer to
// environment names. A grant's payload belongs to its provider.
type Record struct {
	Kind, Reference string
	Env             map[string]string
	Payload         json.RawMessage `json:"-"`
}

func (r Record) String() string   { return "[credential record]" }
func (r Record) GoString() string { return r.String() }
func (r Record) clone() Record {
	r.Env = maps.Clone(r.Env)
	r.Payload = slices.Clone(r.Payload)
	return r
}
func (r Record) valid() bool {
	switch r.Kind {
	case Grant:
		return r.Reference == "" && r.Env == nil && json.Valid(r.Payload)
	case APIKey:
		if r.Payload != nil || r.Reference != "" && !IsRef(r.Reference) {
			return false
		}
		for k, v := range r.Env {
			if !IsRef(k) || !IsRef(v) {
				return false
			}
		}
		return true
	}
	return false
}

type Entry struct {
	Key  Key
	Kind string
}
type listener struct{ notify func(Key) }
type notification struct {
	key       Key
	listeners []*listener
}
type Store struct {
	write    sync.Mutex
	mu       sync.RWMutex
	records  map[Key]Record
	versions map[Key]uint64
	order    []Key
	closed   bool
	watchers []*listener
	queue    []notification
	draining bool
}

func NewStore() *Store { return &Store{records: map[Key]Record{}, versions: map[Key]uint64{}} }
func (s *Store) Read(key Key) (Record, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	value, ok := s.records[key]
	return value.clone(), ok
}
func (s *Store) status(key Key) (uint64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.records[key]
	return s.versions[key], ok
}
func (s *Store) List() []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Entry, 0, len(s.order))
	for _, k := range s.order {
		out = append(out, Entry{k, s.records[k].Kind})
	}
	return out
}
func (s *Store) Subscribe(fn func(Key)) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := &listener{fn}
	if !s.closed {
		s.watchers = append(s.watchers, item)
	}
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.watchers = slices.DeleteFunc(s.watchers, func(x *listener) bool { return x == item })
	}
}
func (s *Store) Set(key Key, value Record) error {
	return s.Modify(key, func(*Record) (*Record, error) { return &value, nil })
}
func (s *Store) Delete(key Key) error { return s.change(key, nil) }
func (s *Store) Modify(key Key, edit func(*Record) (*Record, error)) error {
	if edit == nil {
		return ErrInvalid
	}
	return s.change(key, edit)
}

// Writers serialize the whole read-modify-write operation. Publishing happens
// outside both locks so a subscriber can read or enqueue its own update.
func (s *Store) change(key Key, edit func(*Record) (*Record, error)) error {
	if _, e := ParseKey(string(key)); e != nil {
		return e
	}
	drain := false
	s.write.Lock()
	defer func() {
		s.write.Unlock()
		if drain {
			s.drain()
		}
	}()
	if s.closed {
		return ErrClosed
	}
	before, exists := s.Read(key)
	var next *Record
	if edit != nil {
		var old *Record
		if exists {
			old = &before
		}
		r, e := edit(old)
		if e != nil || r == nil {
			return e
		}
		if !r.valid() {
			return ErrInvalid
		}
		next = r
	} else if !exists {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if next == nil {
		delete(s.records, key)
		s.order = slices.DeleteFunc(s.order, func(k Key) bool { return k == key })
	} else {
		s.records[key] = next.clone()
		if !exists {
			s.order = append(s.order, key)
		}
	}
	s.versions[key]++
	s.queue = append(s.queue, notification{key, slices.Clone(s.watchers)})
	if !s.draining {
		s.draining = true
		drain = true
	}
	return nil
}
func safely(fn func()) { defer func() { _ = recover() }(); fn() }
func (s *Store) drain() {
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.draining = false
			s.mu.Unlock()
			return
		}
		n := s.queue[0]
		s.queue[0] = notification{}
		s.queue = s.queue[1:]
		s.mu.Unlock()
		for _, w := range n.listeners {
			safely(func() { w.notify(n.key) })
		}
	}
}
func (s *Store) Close() {
	s.write.Lock()
	defer s.write.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	clear(s.records)
	clear(s.versions)
	s.order = nil
	s.watchers = nil
}
