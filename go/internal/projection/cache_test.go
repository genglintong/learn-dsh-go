package projection

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"
)

type sample struct {
	Header Header  `json:"header"`
	Record Record  `json:"record"`
	Events []Event `json:"events"`
}

func lesson(t *testing.T) sample {
	t.Helper()
	raw, e := os.ReadFile("../../../tests/fixtures/checkpoint.json")
	if e != nil {
		t.Fatal(e)
	}
	var v sample
	if json.Unmarshal(raw, &v) != nil {
		t.Fatal("fixture")
	}
	return v
}
func units() Registry {
	number := func(v any) bool { _, ok := v.(float64); return ok }
	identity := func(x any) any { return x }
	return Registry{
		{Key: "title", Version: 1, Init: func(Header) any { return "" }, Valid: func(v any) bool { _, ok := v.(string); return ok }, Apply: func(v any, e Event) (any, error) {
			if e.Type == "label" {
				return e.Data["title"], nil
			}
			return v, nil
		}, View: identity},
		{Key: "price", Version: 2, Init: func(Header) any { return 0.0 }, Valid: number, Apply: func(v any, e Event) (any, error) {
			if e.Type == "add" {
				return v.(float64) + e.Data["amount"].(float64), nil
			}
			return v, nil
		}, View: identity},
		{Key: "hidden", Version: 1, Init: func(Header) any { return 0.0 }, Valid: number, Apply: func(v any, e Event) (any, error) { return v.(float64) + 1, nil }},
	}
}
func create(t *testing.T, root string) *Cache {
	t.Helper()
	c, e := Open(root, units(), Config{Every: 2, Interval: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	return c
}
func expect(t *testing.T, s *Snapshot, seq int, values map[string]any) {
	t.Helper()
	if s == nil || seq != s.AsOfSeq || !reflect.DeepEqual(values, s.Values) {
		t.Fatal("projection mismatch", s)
	}
}
func save(t *testing.T, c *Cache, v sample) {
	t.Helper()
	if e := c.Save(v.Header.ID, v.Record); e != nil {
		t.Fatal(e)
	}
}
func TestVisible(t *testing.T) {
	v := lesson(t)
	h := v.Header
	c := create(t, t.TempDir())
	save(t, c, v)
	expect(t, c.View(h), 0, map[string]any{"title": "basket", "price": 7.0})
	expect(t, c.View(h, "price"), 1, map[string]any{"price": 7.0})
	if c.View(h, "hidden") != nil || c.Predecessor(h) != nil {
		t.Fatal("private unit or current version")
	}
	for _, patch := range []func(*Header){func(h *Header) { h.CWD = "/elsewhere" }, func(h *Header) { h.Seeded = true }, func(h *Header) { h.Created++ }, func(h *Header) { h.Version++ }} {
		other := h
		patch(&other)
		if c.View(other) != nil {
			t.Fatal("foreign lifecycle")
		}
	}
	h.Version++
	expect(t, c.Predecessor(h), 0, map[string]any{"title": "basket"})
	v.Record.Identity.Version = 0
	save(t, c, v)
	expect(t, c.Predecessor(v.Header), 0, map[string]any{"title": "basket"})
}
func TestFloorAndRestore(t *testing.T) {
	v := lesson(t)
	r := units()
	rows := v.Record.Rows
	if n, ok := r.Floor(rows); !ok || n != 0 {
		t.Fatal("missing anchor")
	}
	rows["hidden"] = Row{1, 0, 1.0}
	if n, _ := r.Floor(rows); n != 0 {
		t.Fatal("seq zero anchor")
	}
	rows["title"] = Row{1, 1, "basket"}
	rows["hidden"] = Row{1, 1, 2.0}
	if n, _ := r.Floor(rows); n != 1 {
		t.Fatal("floor", n)
	}
	state, view, e := r.Restore(rows, v.Events[1:], 1, v.Header)
	if e != nil {
		t.Fatal(e)
	}
	expect(t, view, 3, map[string]any{"title": "checkout", "price": 8.0})
	if state["hidden"] != (Row{1, 3, 4.0}) || len(state) != 3 {
		t.Fatal("unregistered state leaked")
	}
	rows["price"] = Row{1, 1, 100.0}
	if n, _ := r.Floor(rows); n != 0 {
		t.Fatal("version mismatch")
	}
	if _, _, e = r.Restore(rows, v.Events[1:], 1, v.Header); e == nil {
		t.Fatal("gap silently accepted")
	}
	for _, p := range []Row{{1, 1, 100.0}, {2, 7, 100.0}} {
		rows["price"] = p
		_, view, e = r.Restore(rows, v.Events, 0, v.Header)
		if e != nil {
			t.Fatal(e)
		}
		expect(t, view, 3, map[string]any{"title": "checkout", "price": 8.0})
	}
	if _, _, e = r.Restore(nil, []Event{v.Events[0], v.Events[2]}, 0, v.Header); e == nil {
		t.Fatal("missing event")
	}
}
func TestRecovery(t *testing.T) {
	v := lesson(t)
	c := create(t, t.TempDir())
	v.Record.Rows["price"] = Row{2, 1, false}
	save(t, c, v)
	expect(t, c.View(v.Header), 0, map[string]any{"title": "basket"})
	_, snap, e := c.Hydrate(v.Header, v.Events)
	if e != nil {
		t.Fatal(e)
	}
	expect(t, snap, 3, map[string]any{"title": "checkout", "price": 8.0})
	v.Header.Seeded = true
	v.Record.Identity.Seeded = true
	v.Record.Identity.Inherited = 1
	v.Record.Rows["price"] = Row{2, 1, 99.0}
	save(t, c, v)
	expect(t, c.View(v.Header, "price"), 1, map[string]any{"price": 99.0})
	for _, n := range []int{1, 2} {
		v.Header.Inherited = n
		_, snap, e = c.Hydrate(v.Header, v.Events)
		if e != nil {
			t.Fatal(e)
		}
		want := 8.0
		if n == 1 {
			want = 100.0
		}
		expect(t, snap, 3, map[string]any{"title": "checkout", "price": want})
	}
	snap, e = c.Cold(v.Header, v.Events)
	if e != nil {
		t.Fatal(e)
	}
	expect(t, snap, 3, map[string]any{"title": "checkout", "price": 8.0})
	expect(t, c.View(v.Header, "price"), 3, map[string]any{"price": 8.0})
}

func TestFlushTriggers(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		v := lesson(t)
		c, e := Open(dir, units(), Config{Every: 2, Interval: time.Second})
		if e != nil {
			t.Fatal(e)
		}
		defer c.Close()
		s, e := c.Track(v.Header, nil)
		if e != nil {
			t.Fatal(e)
		}
		cursor := func(seq int) {
			t.Helper()
			if got := c.View(v.Header); got == nil || got.AsOfSeq != seq {
				t.Fatal("watermark", got, "want", seq)
			}
		}
		cursor(-1)
		s.Observe(v.Events[0])
		cursor(-1)
		time.Sleep(500 * time.Millisecond)
		cursor(-1)
		s.Observe(v.Events[1])
		cursor(1)
		s.Observe(v.Events[2])
		time.Sleep(600 * time.Millisecond)
		synctest.Wait()
		cursor(1)
		time.Sleep(410 * time.Millisecond)
		synctest.Wait()
		cursor(2)
		s.Observe(Event{Seq: 3, Type: "turn/end"})
		cursor(3)
		s.Observe(Event{Seq: 4, Type: "step/start"})
		cursor(3)
		s.Close()
		s.Close()
		cursor(4)
		s.Observe(Event{Seq: 5, Type: "turn/end"})
		cursor(4)
	})
}
func TestBackupAndSkip(t *testing.T) {
	dir := t.TempDir()
	table := filepath.Join(dir, "session_projcache", "sessions")
	if e := os.MkdirAll(table, 0700); e != nil {
		t.Fatal(e)
	}
	v := lesson(t)
	row := v.Record
	old := map[string]any{"version": 3, "record": row}
	valid, _ := json.Marshal(old)
	for name, text := range map[string]string{
		"demo": string(valid), "cut": "{", "bad": `{"version":7,"record":{"identity":{"createdAt":1},"rows":{"price":{"ver":1,"seq":0}}}}`,
	} {
		if e := os.WriteFile(filepath.Join(table, name+".json"), []byte(text), 0600); e != nil {
			t.Fatal(e)
		}
	}
	c := create(t, dir)
	expect(t, c.View(v.Header), 0, map[string]any{"price": 7.0, "title": "basket"})
	files, e := filepath.Glob(filepath.Join(table, "bad.json.bak.*"))
	if e != nil || len(files) != 1 {
		t.Fatal("invalid record")
	}
	if _, e = os.Stat(filepath.Join(table, "cut.json")); e != nil {
		t.Fatal("invalid envelope")
	}
}
