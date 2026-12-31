package storage

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type uncertainBackend struct{ calls int }
type uncertainUnit struct{ owner *uncertainBackend }

func (b *uncertainBackend) Open(Spec) (Unit, error) { return &uncertainUnit{b}, nil }
func (b *uncertainBackend) Close() error            { return nil }
func (u *uncertainUnit) Load() (Snapshot, error) {
	s := basket().empty()
	s.Tables[prices]["A"] = Value("7")
	return s, nil
}
func (u *uncertainUnit) Backup(string, string) error    { return ErrInvalid }
func (u *uncertainUnit) Close() error                   { return nil }
func (u *uncertainUnit) Apply(Snapshot, []Change) error { u.owner.calls++; return ErrUncertain }

func TestUncertainState(t *testing.T) {
	s := New("fake", nil)
	defer s.Close()
	backend := &uncertainBackend{}
	_, e := s.Register("fake", backend)
	must(t, e)
	d := opened(t, s, basket())
	s.Domains.Subscribe(func(Change) { t.Error("unexpected change") })
	for _, key := range []string{"A", "B"} {
		if e = d.Put(prices, key, Value("8")); !errors.Is(e, ErrUncertain) {
			t.Fatal(e)
		}
	}
	if _, e = d.Get(prices, "A"); !errors.Is(e, ErrUncertain) {
		t.Fatal(e)
	}
	if _, e = d.Global(); !errors.Is(e, ErrUncertain) {
		t.Fatal(e)
	}
	if backend.calls != 1 {
		t.Fatal("uncertain state reached backend twice")
	}
	must(t, d.Close())
	if read(t, opened(t, s, basket()), "A") != "7" {
		t.Fatal("reopen")
	}
}

func TestDetachedChangeAndReentry(t *testing.T) {
	s, _ := shop(t)
	d := opened(t, s, split())
	var seen []string
	off := s.Domains.Subscribe(func(c Change) {
		c.Value[0] = '9'
		if c.Key == "A" {
			must(t, d.Put(prices, "B", Value("8")))
		}
		panic("synthetic listener failure")
	})
	s.Domains.Subscribe(func(c Change) { seen = append(seen, c.Key+string(c.Value)) })
	input := Value("7")
	must(t, d.Put(prices, "A", input))
	input[0] = '6'
	off()
	off()
	alias, e := d.Get(prices, "A")
	must(t, e)
	alias[0] = '5'
	if read(t, d, "A") != "7" || !slices.Equal(seen, []string{"A7", "B8"}) {
		t.Fatal(seen)
	}
	if _, e = d.Update(prices, "A", func(v Value) (Value, error) { v[0] = '0'; return v, ErrInvalid }); e == nil || read(t, d, "A") != "7" {
		t.Fatal("failed callback changed state")
	}
}

func TestLocalCacheGuard(t *testing.T) {
	s, dir := shop(t)
	file := filepath.Join(dir, "basket.json")
	must(t, os.WriteFile(file, []byte(`{"unit":{"name":"basket","version":1},"tables":{"prices":{"../../outside":7}}}`), 0600))
	if _, e := s.Domains.Open(split()); !errors.Is(e, ErrKey) {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(dir, "outside.json")); !os.IsNotExist(e) {
		t.Fatal("unsafe legacy entry")
	}
	out := t.TempDir()
	if os.Symlink(out, filepath.Join(dir, "basket")) != nil {
		t.Skip("no symlinks")
	}
	if _, e := s.Domains.Open(split()); e == nil {
		t.Fatal("linked unit")
	}
}
func TestRepeatBackups(t *testing.T) {
	s, root := shop(t)
	dir := filepath.Join(root, "basket", prices)
	must(t, os.MkdirAll(dir, 0700))
	for _, doc := range []string{`{"version":2,"record":"bad"}`, `{"version":2,"record":false}`} {
		must(t, os.WriteFile(filepath.Join(dir, "B.json"), []byte(doc), 0600))
		must(t, opened(t, s, split()).Close())
	}
	files, e := os.ReadDir(dir)
	must(t, e)
	if len(files) != 2 {
		t.Fatal("backup overwritten")
	}
}

func TestCloseOldUnitTwice(t *testing.T) {
	backend := NewJSONBackend(t.TempDir())
	defer backend.Close()
	first, e := backend.Open(basket())
	must(t, e)
	must(t, first.Close())
	live, e := backend.Open(basket())
	must(t, e)
	defer live.Close()
	must(t, first.Close())
	if _, e = backend.Open(basket()); e != ErrAlreadyOpen {
		t.Fatal("late close evicted active unit", e)
	}
}
