package profile

import (
	"bytes"
	"context"
	"dsh-lesson/internal/atomicwrite"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

const header = "# Basket pricing\n"

var initial = Selection{"sample", "store", "low"}
var next = Selection{"sample", "new", ""}

func probe(id string, cfg Row) Row { return Row{"id": id, "name": "cordis:probe", "config": cfg} }
func setup(t *testing.T) Options {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, "profiles", "test")
	if os.MkdirAll(dir, 0700) != nil || os.WriteFile(filepath.Join(dir, PatchFile), []byte(header+template), 0600) != nil {
		t.Fatal("fixture")
	}
	return Options{Dir: dir, Home: home, Bundle: []Row{
		{"id": "config-editor", "name": "cordis:editor"},
		{"id": DefaultID, "name": "cordis:model", "config": initial.Fields()},
		probe("shelf", Row{"label": "base"}),
		{"id": "closed", "name": "cordis:probe", "config": Row{}, "disabled": true},
	}, Validate: func(m Row) error {
		if config(m["config"])["invalid"] == true {
			return ErrInvalid
		}
		return nil
	},
		Activate: func(m Row) error {
			if config(m["config"])["fail"] == true {
				return ErrActivation
			}
			return nil
		}}
}
func start(t *testing.T, o Options) *Editor {
	t.Helper()
	e, err := Open(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}
func readDoc(t *testing.T, e *Editor) string {
	t.Helper()
	raw, err := os.ReadFile(e.Path())
	if err != nil {
		t.Fatal("cannot read")
	}
	return string(raw)
}
func checkTemplate(t *testing.T, e *Editor) {
	t.Helper()
	if readDoc(t, e) != header+template {
		t.Fatal("reset must keep header and clear overrides")
	}
}
func entry(e *Editor, id string) Entry {
	for _, it := range e.Configuration() {
		if identity(it.Options) == id {
			return it
		}
	}
	return Entry{}
}
func set(next Row) Change { return func(Row, Row) (Row, error) { return next, nil } }
func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type blockingEditor struct {
	*Editor
	entered, release chan struct{}
	calls            atomic.Int32
}

func (b *blockingEditor) Edit(ctx context.Context, id string, change Change) error {
	if b.calls.Add(1) == 1 {
		close(b.entered)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-b.release:
			return ErrIO
		}
	}
	return b.Editor.Edit(ctx, id, change)
}
func TestProfileDefaults(t *testing.T) {
	o := setup(t)
	e := start(t, o)
	service := NewDefault(e, DefaultID, Selection{})
	if service.CurrentSelection() != initial {
		t.Fatal("initial")
	}
	copy := service.CurrentSelection()
	copy.Model = "other"
	if service.CurrentSelection() != initial {
		t.Fatal("mutated")
	}
	require(t, service.SaveSelection(t.Context(), next))
	state := entry(e, DefaultID)
	if service.CurrentSelection() != next || !reflect.DeepEqual(state.Inherited, initial.Fields()) || !reflect.DeepEqual(state.Override, next.Fields()) {
		t.Fatal("must replace entire selection")
	}
	if info, err := os.Stat(e.Path()); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("private write")
	}
	e.Close()
	e = start(t, o)
	delayed := &blockingEditor{Editor: e, entered: make(chan struct{}), release: make(chan struct{})}
	service = NewDefault(delayed, DefaultID, Selection{})
	if service.CurrentSelection() != next {
		t.Fatal("restart")
	}
	first := service.Enqueue(t.Context(), Selection{"sample", "denied", ""})
	<-delayed.entered
	second := service.Enqueue(t.Context(), initial)
	if delayed.calls.Load() != 1 {
		t.Fatal("overlap")
	}
	close(delayed.release)
	if !errors.Is(<-first, ErrIO) {
		t.Fatal("wrong failure")
	}
	require(t, <-second)
	if delayed.calls.Load() != 2 || service.CurrentSelection() != initial {
		t.Fatal("queue poisoned")
	}
	checkTemplate(t, e)
	for _, standalone := range []*AgentDefaultModel{NewDefault(nil, DefaultID, initial), NewDefault(e, "absent", initial)} {
		require(t, standalone.SaveSelection(t.Context(), next))
		if standalone.CurrentSelection() != initial {
			t.Fatal("standalone persistence")
		}
	}
}
func TestProfileEdit(t *testing.T) {
	e, c := start(t, setup(t)), t.Context()
	if e.Insert(c, probe("closed", Row{})) != ErrExists || e.Remove(c, "shelf") != ErrInherited {
		t.Fatal("ownership")
	}
	require(t, e.Insert(c, probe("a", Row{"label": "first"})))
	require(t, e.Insert(c, probe("b", Row{})))
	if len(e.Snapshot().Patches) != 1 || !entry(e, "a").Inserted {
		t.Fatal("trailing insert")
	}
	require(t, e.Edit(c, "a", set(Row{"label": "new"})))
	a := entry(e, "a")
	if a.Inherited["label"] != "first" || a.Override["label"] != "new" {
		t.Fatal("entry sources")
	}
	require(t, e.Insert(c, probe("c", Row{})))
	if len(e.Snapshot().Patches) != 3 {
		t.Fatal("override order")
	}
	require(t, e.Remove(c, "a"))
	if _, ok := e.Lookup("a"); ok {
		t.Fatal("removed entry survived")
	}
	require(t, e.Remove(c, "b"))
	require(t, e.Remove(c, "c"))
	checkTemplate(t, e)
	if e.Edit(c, "closed", set(Row{"label": "after"})) != ErrInactive {
		t.Fatal("active only")
	}
	require(t, e.EditRow(c, "closed", set(Row{"label": "after"})))
	if row, ok := e.Lookup("closed"); !ok || row["disabled"] != true || config(row["config"])["label"] != "after" {
		t.Fatal("disabled row")
	}
}
func TestProfileRestore(t *testing.T) {
	e, c := start(t, setup(t)), t.Context()
	require(t, e.Edit(c, "shelf", set(Row{"label": "prior"})))
	before := readDoc(t, e)
	for key, expected := range map[string]error{"invalid": ErrInvalid, "fail": ErrActivation} {
		if err := e.Edit(c, "shelf", set(Row{key: true})); err != expected || readDoc(t, e) != before || entry(e, "shelf").Override["label"] != "prior" {
			t.Fatal("restore", key, err)
		}
	}
	require(t, e.Edit(c, "shelf", func(_, base Row) (Row, error) { return base, nil }))
	checkTemplate(t, e)
	require(t, os.WriteFile(e.Path(), []byte(header+"- id: shelf\n  config:\n    label: disk\n"), 0600))
	require(t, e.Edit(c, "shelf", func(m, _ Row) (Row, error) { return Row{"label": text(m["label"]) + " next"}, nil }))
	if entry(e, "shelf").Override["label"] != "disk next" {
		t.Fatal("stale edit")
	}
}
func TestProfileOverlay(t *testing.T) {
	o := setup(t)
	o.Overlays = []string{filepath.Join(o.Home, "picker.yml")}
	for file, mode := range map[string]string{filepath.Join(o.Home, PatchFile): "home", o.Overlays[0]: "override"} {
		require(t, os.WriteFile(file, []byte("- id: agent-default-model\n  config:\n    provider: sample\n    model: "+mode+"\n"), 0600))
	}
	e := start(t, o)
	service := NewDefault(e, DefaultID, initial)
	if service.CurrentSelection().Model != "override" || service.SaveSelection(t.Context(), next) != ErrConflict || service.CurrentSelection().Model != "override" {
		t.Fatal("masked assignment")
	}
	checkTemplate(t, e)
}
func TestProfileLock(t *testing.T) {
	o := setup(t)
	e := start(t, o)
	service := NewDefault(e, DefaultID, initial)
	lock := filepath.Join(o.Dir, "package.json.lock")
	require(t, os.WriteFile(lock, []byte(strconv.Itoa(os.Getpid())+"\n"), 0600))
	wait := service.Enqueue(t.Context(), next)
	select {
	case <-wait:
		t.Fatal("ignored active writer")
	case <-time.After(75 * time.Millisecond):
	}
	checkTemplate(t, e)
	require(t, os.Remove(lock))
	require(t, <-wait)
	if service.CurrentSelection() != next {
		t.Fatal("uncommitted")
	}
	require(t, os.WriteFile(lock, []byte("2147483647\n"), 0600))
	require(t, service.SaveSelection(t.Context(), initial))
	checkTemplate(t, e)
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("leaked lock")
	}
}
func TestProfileSymbolic(t *testing.T) {
	o := setup(t)
	raw := []byte("# fixed\n- id: shelf\n  config:\n    expression: !!js dshHomePath('files')\n")
	require(t, os.WriteFile(filepath.Join(o.Dir, PatchFile), raw, 0600))
	e := start(t, o)
	require(t, NewDefault(e, DefaultID, initial).SaveSelection(t.Context(), next))
	if !bytes.Contains([]byte(readDoc(t, e)), []byte("!!js")) || object(entry(e, "shelf").Override["expression"])["__jsExpr"] != "dshHomePath('files')" {
		t.Fatal("lost expression")
	}
}

func TestProfileRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "package.json")
	first, err := atomicwrite.Acquire(t.Context(), path)
	require(t, err)
	first()
	second, err := atomicwrite.Acquire(t.Context(), path)
	require(t, err)
	defer second()
	first()
	if _, err = os.Stat(path + ".lock"); err != nil {
		t.Fatal("repeated release removed successor")
	}
}
