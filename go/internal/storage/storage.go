// Package storage keeps one committed view per named domain. The JSON backend
// stores a complete document or independent, versioned records.
package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"sync"
)

var (
	ErrBackend     = errors.New("backend-not-found")
	ErrDuplicate   = errors.New("duplicate-backend")
	ErrForm        = errors.New("form-not-mounted")
	ErrMounted     = errors.New("duplicate-mount")
	ErrFacet       = errors.New("facet-unsupported")
	ErrVersion     = errors.New("version-mismatch")
	ErrMalformed   = errors.New("malformed-medium")
	ErrUncertain   = errors.New("unknown-state")
	ErrClosed      = errors.New("closed")
	ErrAlreadyOpen = errors.New("already-open")
	ErrInvalid     = errors.New("invalid-record")
	ErrMissingKey  = errors.New("missing-key")
	ErrTable       = errors.New("unknown-table")
	ErrGlobal      = errors.New("missing-global")
	ErrName        = errors.New("invalid-descriptor")
	ErrKey         = errors.New("invalid-record-key")
)

const (
	Single    = "single"
	PerRecord = "per-record"
)

type Value = json.RawMessage
type Validator func(Value) bool
type GlobalSpec struct {
	Initial  Value
	Validate Validator
}
type Spec struct {
	Name               string
	Version            int
	CompatibleVersions []int
	Layout             string
	BackupAndSkip      bool
	Global             *GlobalSpec
	Tables             map[string]Validator
}

var unitName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
var recordKey = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func (s Spec) accepts(v int) bool { return v == s.Version || slices.Contains(s.CompatibleVersions, v) }
func (s Spec) validate() error {
	if !unitName.MatchString(s.Name) || s.Version < 0 || (s.Layout != "" && s.Layout != Single && s.Layout != PerRecord) {
		return ErrName
	}
	for _, v := range s.CompatibleVersions {
		if v < 0 || v >= s.Version {
			return ErrName
		}
	}
	for table := range s.Tables {
		if !unitName.MatchString(table) {
			return ErrName
		}
	}
	if g := s.Global; g != nil && (g.Validate == nil || g.Validate(Value("null")) || !json.Valid(g.Initial) || !g.Validate(g.Initial)) {
		return ErrName
	}
	return nil
}
func (s Spec) clone() Spec {
	s.Tables = maps.Clone(s.Tables)
	s.CompatibleVersions = slices.Clone(s.CompatibleVersions)
	if g := s.Global; g != nil {
		s.Global = &GlobalSpec{bytes.Clone(g.Initial), g.Validate}
	}
	return s
}

type Snapshot struct {
	Global Value                       `json:"global"`
	Tables map[string]map[string]Value `json:"tables"`
}
type Change struct {
	Domain    string
	Table     string
	Key       string
	Operation string
	Value     Value
}

// Apply receives the last committed snapshot and a proposed batch. A backend
// must neither mutate its input nor retain the live maps.
type Unit interface {
	Load() (Snapshot, error)
	Apply(Snapshot, []Change) error
	Backup(table, key string) error
	Close() error
}
type Backend interface {
	Open(Spec) (Unit, error)
	Close() error
}

type slot[T any] struct{ v T }
type registry[T any] struct {
	mu    sync.RWMutex
	slots map[string]*slot[T]
}

func (r *registry[T]) add(name string, v T, duplicate error) (func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.slots == nil {
		r.slots = make(map[string]*slot[T])
	}
	if _, ok := r.slots[name]; ok {
		return nil, duplicate
	}
	entry := &slot[T]{v}
	r.slots[name] = entry
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.slots[name] == entry {
			delete(r.slots, name)
		}
	}, nil
}
func (r *registry[T]) get(name string, missing error) (T, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if entry := r.slots[name]; entry != nil {
		return entry.v, nil
	}
	var zero T
	return zero, missing
}
func (r *registry[T]) values() []T {
	r.mu.RLock()
	defer r.mu.RUnlock()
	values := make([]T, 0, len(r.slots))
	for _, x := range r.slots {
		values = append(values, x.v)
	}
	return values
}

type Store struct {
	backends registry[Backend]
	forms    registry[any]
	Domains  *Facility
}

func New(defaultBackend string, routes map[string]string) *Store {
	s := new(Store)
	s.Domains = &Facility{store: s, fallback: defaultBackend, routes: maps.Clone(routes), reserved: map[string]*Domain{}}
	_, _ = s.Mount("domain", s.Domains)
	return s
}
func NewJSON(root string, routes map[string]string) *Store {
	s := New("json", routes)
	_, _ = s.Register("json", NewJSONBackend(root))
	return s
}
func (s *Store) Register(name string, b Backend) (func(), error) {
	return s.backends.add(name, b, ErrDuplicate)
}
func (s *Store) Backend(name string) (Backend, error) { return s.backends.get(name, ErrBackend) }
func (s *Store) Mount(name string, form any) (func(), error) {
	return s.forms.add(name, form, ErrMounted)
}
func (s *Store) Form(name string) (any, error) { return s.forms.get(name, ErrForm) }
func (s *Store) Close() error {
	err := s.Domains.closeAll()
	for _, b := range s.backends.values() {
		if b != nil {
			err = errors.Join(err, b.Close())
		}
	}
	return err
}
