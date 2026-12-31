package settings

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"sync"

	"dsh-lesson/internal/profile"
)

type Descriptor struct {
	NS           string   `json:"ns"`
	AutoGenerate bool     `json:"autoGenerate"`
	Schema       Wire     `json:"schema"`
	Value        Fields   `json:"value"`
	Revision     int      `json:"revision"`
	Base         Fields   `json:"base"`
	User         Fields   `json:"user"`
	Applies      string   `json:"applies"`
	Secrets      []Secret `json:"secrets"`
}
type Conflict struct{ Expected, Actual int }

func (e *Conflict) Error() string { return "SETTINGS_CONFLICT" }

type revision struct {
	number       int
	signature    [32]byte
	active, auto bool
}
type registration struct {
	schema *Schema
	uid    uint64
	policy *bool
}
type event struct {
	ns     string
	number int
}
type Forms struct {
	editor    *profile.Editor
	mu        sync.Mutex
	next      uint64
	closed    bool
	plugins   map[string]*registration
	revisions map[string]revision
	listeners map[uint64]func(string, int)
}

func New(editor *profile.Editor) *Forms {
	return &Forms{editor: editor, plugins: map[string]*registration{}, revisions: map[string]revision{}, listeners: map[uint64]func(string, int){}}
}
func (f *Forms) Register(ns string, schema *Schema) (func(), error) {
	owned, e := copyJSON(schema)
	if e != nil || ns == "" || owned == nil || owned.Type != "object" {
		return nil, ErrRejected
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || f.plugins[ns] != nil {
		return nil, ErrRejected
	}
	f.next++
	reg := &registration{schema: owned, uid: f.next}
	f.plugins[ns] = reg
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.plugins[ns] == reg {
			delete(f.plugins, ns)
		}
	}, nil
}
func (f *Forms) Configure(ns string, auto bool) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.plugins[ns]
	if f.closed || p == nil || p.policy != nil {
		return nil, ErrRejected
	}
	p.policy = &auto
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if p.policy == &auto {
			p.policy = nil
		}
	}, nil
}
func (f *Forms) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	clear(f.plugins)
	clear(f.listeners)
}
func (f *Forms) OnUpdated(fn func(string, int)) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	id := f.next
	if !f.closed && fn != nil {
		f.listeners[id] = fn
	}
	return func() { f.mu.Lock(); defer f.mu.Unlock(); delete(f.listeners, id) }
}
func (f *Forms) notify(events []event) {
	for _, change := range events {
		f.mu.Lock()
		callbacks := make([]func(string, int), 0, len(f.listeners))
		for _, fn := range f.listeners {
			callbacks = append(callbacks, fn)
		}
		f.mu.Unlock()
		for _, fn := range callbacks {
			fn(change.ns, change.number)
		}
	}
}
func (f *Forms) Reload(c context.Context) error {
	if err := f.editor.Reload(c); err != nil {
		return err
	}
	f.Describe()
	return nil
}
func (f *Forms) Describe() []Descriptor {
	rows, events := f.snapshot()
	f.notify(events)
	return rows
}
func (f *Forms) snapshot() ([]Descriptor, []event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := []Descriptor{}
	events := []event{}
	if f.closed {
		return rows, events
	}
	active := map[string]bool{}
	for _, entry := range f.editor.Configuration() {
		ns, _ := entry.Options["id"].(string)
		p := f.plugins[ns]
		if p == nil || entry.Options["disabled"] == true {
			continue
		}
		form := Form(p.schema)
		if form == nil {
			continue
		}
		raw := fields(entry.Options["config"])
		resolved, _, err := resolve(p.schema, raw, true)
		if err != nil {
			continue
		}
		base, _, err := resolve(p.schema, entry.Inherited, true)
		if err != nil {
			base = entry.Inherited
		}
		data, slots := RedactSecrets(form, Project(form, resolved))
		inherited, _ := RedactSecrets(form, Project(form, base))
		user, _ := RedactSecrets(form, Project(form, entry.Override))
		// Compare the raw tree, including non-live and write-only fields.
		// Retain only a fingerprint, never a second copy in the revision ledger.
		payload, _ := json.Marshal([]any{p.uid, p.schema, raw})
		sig := sha256.Sum256(payload)
		auto := p.policy == nil || *p.policy
		old, seen := f.revisions[ns]
		changed := !old.active || old.signature != sig
		number := old.number
		if seen && changed {
			number++
		}
		if changed || old.auto != auto {
			events = append(events, event{ns, number})
		}
		f.revisions[ns] = revision{number, sig, true, auto}
		active[ns] = true
		rows = append(rows, Descriptor{ns, auto, form.wire(), fields(data), number, fields(inherited), fields(user), "live", slots})
	}
	for _, ns := range keys(f.revisions) {
		r := f.revisions[ns]
		if r.active && !active[ns] {
			r.active = false
			r.number++
			f.revisions[ns] = r
			events = append(events, event{ns, r.number})
		}
	}
	return rows, events
}

type change func(current, base Fields, schema *Schema) (Fields, error)

func (f *Forms) Update(ctx context.Context, ns string, patch Fields, expected *int) error {
	input, e := copyJSON(patch)
	if e != nil || input == nil {
		return ErrRejected
	}
	return f.write(ctx, ns, expected, func(current, _ Fields, _ *Schema) (Fields, error) { return Merge(current, input), nil })
}
func (f *Forms) Replace(ctx context.Context, ns string, section Fields, expected *int) error {
	input, e := copyJSON(section)
	if e != nil || input == nil {
		return ErrRejected
	}
	return f.write(ctx, ns, expected, func(_, base Fields, _ *Schema) (Fields, error) { return Merge(base, input), nil })
}
func (f *Forms) Mutate(ctx context.Context, ns string, ops []Op, expected *int) error {
	input, e := copyJSON(ops)
	if e != nil || input == nil {
		return ErrRejected
	}
	return f.write(ctx, ns, expected, func(current, base Fields, schema *Schema) (Fields, error) {
		for _, op := range input {
			next, err := ApplyPathOp(schema, current, base, op)
			if err != nil {
				return nil, err
			}
			current = next
		}
		return current, nil
	})
}
func (f *Forms) write(ctx context.Context, ns string, expected *int, apply change) error {
	f.mu.Lock()
	reg := f.plugins[ns]
	f.mu.Unlock()
	if reg == nil {
		return ErrRejected
	}
	form := Form(reg.schema)
	if form == nil {
		return ErrRejected
	}
	var events []event
	err := f.editor.Edit(ctx, ns, func(raw, inherited profile.Row) (profile.Row, error) {
		// Edit has already acquired the profile lock and refreshed from disk.
		// Delay listeners until after it releases the lock.
		views, updates := f.snapshot()
		events = updates
		f.mu.Lock()
		same := f.plugins[ns] == reg
		f.mu.Unlock()
		if !same {
			return nil, ErrRejected
		}
		for _, view := range views {
			if view.NS != ns {
				continue
			}
			if expected != nil && view.Revision != *expected {
				return nil, &Conflict{*expected, view.Revision}
			}
			next, err := apply(fields(Project(form, raw)), fields(Project(form, inherited)), reg.schema)
			if err != nil || !permitted(reg.schema, next) {
				return nil, ErrRejected
			}
			patched := Merge(Strip(reg.schema, raw), next)
			if _, _, e := resolve(reg.schema, patched, true); e != nil {
				return nil, ErrRejected
			}
			return patched, nil
		}
		return nil, ErrRejected
	})
	f.notify(events)
	if err == nil {
		f.Describe()
	}
	return err
}
