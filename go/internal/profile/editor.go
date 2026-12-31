package profile

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sync"

	"dsh-lesson/internal/atomicwrite"
)

const PatchFile = "cordis.patch.yml"
const maxDocument = 4 << 20

type Options struct {
	Dir      string
	Bundle   []Row
	Layers   [][]Row
	Home     string
	Overlays []string
	Validate func(Row) error
	Activate func(Row) error
	// Reconcile receives the effective tree. It runs after publishing the
	// patch, and again with the prior tree if activation fails.
	Reconcile func(context.Context, []Row) error
}
type Snapshot struct {
	Entries  []Row
	Patches  []Row
	Warnings int
}
type Entry struct {
	Options   Row
	Inherited Row
	Override  Row
	Inserted  bool
}
type Editor struct {
	opts   Options
	path   string
	gate   chan struct{}
	mu     sync.RWMutex
	live   Snapshot
	closed bool
}

func Open(ctx context.Context, o Options) (*Editor, error) {
	if o.Dir == "" {
		return nil, ErrInvalid
	}
	o.Dir = filepath.Clean(o.Dir)
	o.Bundle = clone(o.Bundle)
	o.Layers = clone(o.Layers)
	o.Overlays = clone(o.Overlays)
	e := &Editor{opts: o, path: filepath.Join(o.Dir, PatchFile), gate: make(chan struct{}, 1)}
	if err := e.Reload(ctx); err != nil {
		return nil, err
	}
	return e, nil
}
func (e *Editor) Path() string { return e.path }
func (e *Editor) Snapshot() Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return clone(e.live)
}
func (e *Editor) Close() {
	e.gate <- struct{}{}
	defer func() { <-e.gate }()
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
}
func (e *Editor) Lookup(id string) (Row, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	m := unique(e.live.Entries)[id]
	return clone(m), m != nil
}
func read(path string, optional bool) ([]byte, error) {
	info, err := os.Lstat(path)
	if optional && errors.Is(err, fs.ErrNotExist) {
		return []byte(template), nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxDocument {
		return nil, ErrIO
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrIO
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(opened, info) {
		return nil, ErrIO
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxDocument+1))
	if err != nil || len(raw) > maxDocument {
		return nil, ErrIO
	}
	return raw, nil
}
func (e *Editor) compose(patches []Row) (Snapshot, error) {
	layers := [][]Row{{{"insert": e.opts.Bundle}}}
	layers = append(layers, e.opts.Layers...)
	layers = append(layers, patches)
	paths := e.opts.Overlays
	home := e.opts.Home != ""
	if home {
		paths = append([]string{filepath.Join(e.opts.Home, PatchFile)}, paths...)
	}
	for i, file := range paths {
		raw, err := read(file, i == 0 && home)
		if err != nil {
			return Snapshot{}, err
		}
		_, layer, err := documentOf(raw)
		if err != nil {
			return Snapshot{}, err
		}
		layers = append(layers, layer)
	}
	entries, warnings := Compose(layers...)
	return Snapshot{Entries: entries, Patches: clone(patches), Warnings: warnings}, nil
}
func (e *Editor) read() ([]byte, *document, Snapshot, error) {
	raw, err := read(e.path, true)
	if err != nil {
		return nil, nil, Snapshot{}, err
	}
	d, patches, err := documentOf(raw)
	if err != nil {
		return nil, nil, Snapshot{}, err
	}
	s, err := e.compose(patches)
	return raw, d, s, err
}
func (e *Editor) apply(ctx context.Context, s Snapshot, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	old := e.Snapshot()
	if !force && reflect.DeepEqual(old, s) {
		return nil
	}
	previous := unique(old.Entries)
	for _, row := range flattened(s.Entries) {
		if row["disabled"] == true || !force && reflect.DeepEqual(previous[identity(row)], row) {
			continue
		}
		if e.opts.Validate != nil && e.opts.Validate(clone(row)) != nil {
			return ErrInvalid
		}
		if e.opts.Activate != nil && e.opts.Activate(clone(row)) != nil {
			return ErrActivation
		}
	}
	if e.opts.Reconcile != nil && e.opts.Reconcile(ctx, clone(s.Entries)) != nil {
		return ErrActivation
	}
	e.mu.Lock()
	e.live = s
	e.mu.Unlock()
	return nil
}

func (e *Editor) exclusive(ctx context.Context, write bool, op func() error) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case e.gate <- struct{}{}:
	}
	defer func() { <-e.gate }()
	if e.closed {
		return ErrUnavailable
	}
	if write {
		release, err := atomicwrite.Acquire(ctx, filepath.Join(e.opts.Dir, "package.json"))
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, context.DeadlineExceeded) {
				return ErrBusy
			}
			return ErrIO
		}
		defer release()
	}
	return op()
}
func (e *Editor) Reload(ctx context.Context) error {
	return e.exclusive(ctx, false, func() error {
		_, _, next, err := e.read()
		if err != nil {
			return err
		}
		return e.apply(ctx, next, false)
	})
}
func (e *Editor) inherited(s Snapshot, id string) Row {
	patches := clone(s.Patches)
	for _, row := range patches {
		if identity(row) == id && row["insert"] == nil {
			delete(row, "config")
		}
	}
	layers := [][]Row{{{"insert": e.opts.Bundle}}}
	layers = append(layers, e.opts.Layers...)
	tree, _ := Compose(append(layers, patches)...)
	return clone(config(unique(tree)[id]["config"]))
}
func (e *Editor) Configuration() []Entry {
	s := e.Snapshot()
	candidates := unique(s.Entries)
	inserted := map[string]bool{}
	overrides := map[string]Row{}
	for _, patch := range s.Patches {
		for _, entry := range rows(patch["insert"]) {
			inserted[identity(entry)] = true
		}
		if v := object(patch["config"]); v != nil {
			overrides[identity(patch)] = v
		}
	}
	out := []Entry{}
	for _, row := range flattened(s.Entries) {
		id := identity(row)
		if candidates[id] == nil {
			continue
		}
		out = append(out, Entry{row, e.inherited(s, id), clone(config(overrides[id])), inserted[id]})
	}
	return out
}

func publish(path string, data []byte) error {
	if atomicwrite.Publish(path, data) != nil {
		return ErrIO
	}
	return nil
}

type mutation func(*document, Snapshot) (string, Row, error)

func (e *Editor) commit(ctx context.Context, rewrite mutation) error {
	return e.exclusive(ctx, true, func() error {
		before, doc, previous, err := e.read()
		if err != nil {
			return err
		}
		if err = e.apply(ctx, previous, false); err != nil {
			return err
		}
		id, expected, err := rewrite(doc, previous)
		if err != nil {
			return err
		}
		after, err := doc.render()
		if err != nil || len(after) > maxDocument {
			return ErrInvalid
		}
		_, patches, err := documentOf(after)
		if err != nil {
			return err
		}
		next, err := e.compose(patches)
		if err != nil {
			return err
		}
		if expected != nil {
			found := unique(next.Entries)[id]
			if found == nil || !reflect.DeepEqual(config(found["config"]), expected) {
				return ErrConflict
			}
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		current, err := read(e.path, true)
		if err != nil || !bytes.Equal(current, before) {
			return ErrConflict
		}
		if err = publish(e.path, after); err != nil {
			return err
		}
		if err = e.apply(ctx, next, false); err != nil {
			current, recheck := read(e.path, false)
			if recheck != nil || !bytes.Equal(current, after) || publish(e.path, before) != nil {
				return ErrRollback
			}
			if e.apply(context.WithoutCancel(ctx), previous, true) != nil {
				return ErrRollback
			}
			return err
		}
		return nil
	})
}

type Change func(current, inherited Row) (Row, error)

func (e *Editor) Edit(ctx context.Context, id string, change Change) error {
	return e.replace(ctx, id, change, true)
}
func (e *Editor) EditRow(ctx context.Context, id string, change Change) error {
	return e.replace(ctx, id, change, false)
}
func (e *Editor) replace(ctx context.Context, id string, change Change, active bool) error {
	prior, ok := e.Lookup(id)
	if !ok || change == nil {
		return ErrUnavailable
	}
	return e.commit(ctx, func(d *document, s Snapshot) (string, Row, error) {
		entry := unique(s.Entries)[id]
		if entry == nil || entry["name"] != prior["name"] {
			return "", nil, ErrUnavailable
		}
		if active && entry["disabled"] == true {
			return "", nil, ErrInactive
		}
		inherited := e.inherited(s, id)
		proposed, err := change(clone(config(entry["config"])), clone(inherited))
		if err != nil {
			return "", nil, err
		}
		next := clone(proposed)
		if next == nil {
			return "", nil, ErrInvalid
		}
		if entry["disabled"] != true && e.opts.Validate != nil {
			test := clone(entry)
			test["config"] = clone(next)
			if e.opts.Validate(test) != nil {
				return "", nil, ErrInvalid
			}
		}
		d.replace(id, text(entry["name"]), next, inherited)
		return id, next, nil
	})
}
func (e *Editor) Insert(ctx context.Context, row Row) error {
	node := clone(row)
	id := identity(node)
	if id == "" || text(node["name"]) == "" || object(node["config"]) == nil {
		return ErrInvalid
	}
	return e.commit(ctx, func(d *document, s Snapshot) (string, Row, error) {
		if _, exists := unique(s.Entries)[id]; exists {
			return "", nil, ErrExists
		}
		d.insert(Row{"id": id, "name": node["name"], "config": node["config"]})
		return id, config(node["config"]), nil
	})
}
func (e *Editor) Remove(ctx context.Context, id string) error {
	prior, ok := e.Lookup(id)
	if !ok {
		return ErrUnavailable
	}
	return e.commit(ctx, func(d *document, s Snapshot) (string, Row, error) {
		current := unique(s.Entries)[id]
		if current == nil || current["name"] != prior["name"] {
			return "", nil, ErrUnavailable
		}
		return "", nil, d.remove(id)
	})
}
