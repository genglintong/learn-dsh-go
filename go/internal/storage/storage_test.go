package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const prices = "prices"

func basket() Spec {
	integer := func(v Value) bool { _, err := strconv.Atoi(string(v)); return err == nil }
	return Spec{Name: "basket", Version: 2, CompatibleVersions: []int{1}, Global: &GlobalSpec{Initial: Value("1"), Validate: integer}, Tables: map[string]Validator{prices: integer}}
}
func split() Spec { s := basket(); s.Layout = PerRecord; s.BackupAndSkip = true; return s }
func shop(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s := NewJSON(dir, map[string]string{"routed": "other"})
	t.Cleanup(func() { s.Close() })
	return s, dir
}
func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func opened(t *testing.T, s *Store, spec Spec) *Domain {
	t.Helper()
	d, e := s.Domains.Open(spec)
	must(t, e)
	return d
}
func read(t *testing.T, d *Domain, k string) string {
	t.Helper()
	v, e := d.Get(prices, k)
	must(t, e)
	return string(v)
}
func fixture(t *testing.T, path string) {
	t.Helper()
	data, e := os.ReadFile("../../../tests/fixtures/basket.json")
	must(t, e)
	must(t, os.WriteFile(path, data, 0600))
}
func document(t *testing.T, path, want string) {
	t.Helper()
	data, e := os.ReadFile(path)
	must(t, e)
	var a, b any
	must(t, json.Unmarshal(data, &a))
	must(t, json.Unmarshal([]byte(want), &b))
	if !reflect.DeepEqual(a, b) {
		t.Fatal("unexpected stored document")
	}
}
func TestOwnership(t *testing.T) {
	s, _ := shop(t)
	for _, patch := range []func(*Spec){
		func(v *Spec) { v.Name = "../other" }, func(v *Spec) { v.Version = -1 }, func(v *Spec) { v.CompatibleVersions = []int{2} }, func(v *Spec) { v.Layout = "flat" }, func(v *Spec) { v.Tables["a.b"] = nil }, func(v *Spec) { v.Global.Validate = func(Value) bool { return true } },
	} {
		spec := basket()
		patch(&spec)
		if _, e := s.Domains.Open(spec); e == nil {
			t.Fatal("invalid spec")
		}
	}
	d := opened(t, s, basket())
	if _, e := s.Domains.Open(basket()); !errors.Is(e, ErrAlreadyOpen) {
		t.Fatal(e)
	}
	if d != s.Domains.Get("basket") {
		t.Fatal("missing handle")
	}
	if _, e := d.Get("missing", "A"); e == nil {
		t.Fatal("unknown table")
	}
	g, e := d.Global()
	must(t, e)
	if string(g) != "1" {
		t.Fatal("initial")
	}
	must(t, d.Close())
	must(t, d.Close())
	if _, e := d.Global(); !errors.Is(e, ErrClosed) {
		t.Fatal(e)
	}
	if opened(t, s, basket()) == d {
		t.Fatal("stale handle")
	}
}
func TestCommit(t *testing.T) {
	s, dir := shop(t)
	d := opened(t, s, basket())
	var got []string
	off := s.Domains.Subscribe(func(c Change) {
		size, e := d.Size(prices)
		must(t, e)
		got = append(got, fmt.Sprintf("%s.%s.%s.%s.%s.%d", c.Domain, c.Table, c.Key, c.Operation, c.Value, size))
	})
	defer off()
	inc := func(v Value) (Value, error) { return Value("8"), nil }
	if _, e := d.Update(prices, "A", inc); !errors.Is(e, ErrMissingKey) {
		t.Fatal(e)
	}
	if ok, e := d.Delete(prices, "A"); e != nil || ok {
		t.Fatal(e)
	}
	must(t, d.Put(prices, "A", Value("7")))
	before, e := d.Entries(prices)
	must(t, e)
	_, e = d.Update(prices, "A", inc)
	must(t, e)
	_, e = d.Update(prices, "A", func(v Value) (Value, error) {
		if string(v) != "8" {
			t.Fatal("stale")
		}
		return Value("16"), nil
	})
	must(t, e)
	must(t, d.Put(prices, "B", Value("7")))
	must(t, d.SetGlobal(Value("3")))
	if len(before) != 1 || string(before["A"]) != "7" {
		t.Fatal("unstable snapshot")
	}
	keys, e := d.Keys(prices)
	must(t, e)
	if !slices.Equal(keys, []string{"A", "B"}) {
		t.Fatal(keys)
	}
	path := filepath.Join(dir, "basket.json")
	document(t, path, `{"unit":{"name":"basket","version":2},"global":3,"tables":{"prices":{"A":16,"B":7}}}`)
	if f, e := os.Stat(path); e != nil || runtime.GOOS != "windows" && f.Mode().Perm() != 0600 {
		t.Fatal("private file mode")
	}
	if n, e := d.DeleteMany(prices, []string{"A", "A", "X", "B"}); n != 2 || e != nil {
		t.Fatal(n, e)
	}
	want := []string{"basket.prices.A.put.7.1", "basket.prices.A.put.8.1", "basket.prices.A.put.16.1", "basket.prices.B.put.7.2", "basket...put.3.2", "basket.prices.A.deleted..0", "basket.prices.B.deleted..0"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
	must(t, d.Close())
	next := opened(t, s, basket())
	g, e := next.Global()
	must(t, e)
	if string(g) != "3" || read(t, next, "A") != "" {
		t.Fatal("restart")
	}
}
func TestUpgrade(t *testing.T) {
	s, dir := shop(t)
	path := filepath.Join(dir, "basket.json")
	fixture(t, path)
	spec := basket()
	spec.CompatibleVersions = nil
	if _, e := s.Domains.Open(spec); !errors.Is(e, ErrVersion) {
		t.Fatal(e)
	}
	d := opened(t, s, basket())
	g, e := d.Global()
	must(t, e)
	if string(g) != "3" || read(t, d, "A") != "7" {
		t.Fatal("open old")
	}
	data, e := os.ReadFile(path)
	must(t, e)
	if !bytes.Contains(data, []byte("previous")) {
		t.Fatal("rewrote on read")
	}
	must(t, d.Put(prices, "B", Value("9")))
	must(t, d.Close())
	document(t, path, `{"unit":{"name":"basket","version":2},"global":3,"tables":{"prices":{"A":7,"B":9}}}`)
	for input, want := range map[string]error{
		`{"unit":{"name":"basket","version":1},"global":"bad","tables":{}}`:      ErrInvalid,
		`{"unit":{"name":"basket","version":2},"tables":{"prices":{"A":"bad"}}}`: ErrInvalid,
		`{"unit":{"name":"another","version":2},"tables":{}}`:                    ErrMalformed, "{": ErrMalformed,
	} {
		must(t, os.WriteFile(path, []byte(input), 0600))
		if _, e := s.Domains.Open(basket()); !errors.Is(e, want) {
			t.Fatal(want, e)
		}
	}
}
func TestSplit(t *testing.T) {
	s, dir := shop(t)
	legacy := filepath.Join(dir, "basket.json")
	fixture(t, legacy)
	d := opened(t, s, split())
	g, e := d.Global()
	must(t, e)
	if string(g) != "1" || read(t, d, "A") != "7" || read(t, d, "B") != "8" {
		t.Fatal("split bootstrap")
	}
	document(t, filepath.Join(dir, "basket", prices, "A.json"), `{"version":2,"record":7}`)
	if d.Put(prices, "../jump", Value("9")) == nil {
		t.Fatal("unsafe key")
	}
	must(t, d.SetGlobal(Value("4")))
	_, e = d.DeleteMany(prices, []string{"A", "B"})
	must(t, e)
	must(t, d.Close())
	d = opened(t, s, split())
	g, e = d.Global()
	must(t, e)
	if string(g) != "4" || read(t, d, "A") != "" {
		t.Fatal("old value revived")
	}
	if _, e = os.Stat(legacy); e != nil {
		t.Fatal("old file lost")
	}
}
func TestRepair(t *testing.T) {
	s, root := shop(t)
	dir := filepath.Join(root, "basket", prices)
	must(t, os.MkdirAll(dir, 0700))
	for k, v := range map[string]string{"A": `{"version":1,"record":7}`, "B": `{"version":2,"record":"bad"}`, "C": `{"version":3,"record":8}`, "D": "{", "E.q": `{"version":2,"record":9}`} {
		must(t, os.WriteFile(filepath.Join(dir, k+".json"), []byte(v), 0600))
	}
	spec := split()
	spec.BackupAndSkip = false
	if _, e := s.Domains.Open(spec); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	d := opened(t, s, split())
	v, e := d.Entries(prices)
	must(t, e)
	if len(v) != 1 || string(v["A"]) != "7" {
		t.Fatal("unexpected records")
	}
	files, e := os.ReadDir(dir)
	must(t, e)
	backups := 0
	for _, f := range files {
		if strings.HasPrefix(f.Name(), "B.json.bak.") && len(f.Name()) == len("B.json.bak.")+12 {
			backups++
			document(t, filepath.Join(dir, f.Name()), `{"version":2,"record":"bad"}`)
		}
	}
	if backups != 1 || len(files) != 5 {
		t.Fatal("backup policy")
	}
}
func TestRollback(t *testing.T) {
	s, root := shop(t)
	d := opened(t, s, split())
	events := 0
	s.Domains.Subscribe(func(Change) { events++ })
	must(t, d.Put(prices, "A", Value("7")))
	must(t, d.Put(prices, "B", Value("8")))
	dir := filepath.Join(root, "basket", prices)
	block := filepath.Join(dir, "B.json.deleting")
	must(t, os.Mkdir(block, 0700))
	if _, e := d.DeleteMany(prices, []string{"A", "B"}); e == nil || events != 2 || read(t, d, "A") != "7" {
		t.Fatal("partial deletion")
	}
	document(t, filepath.Join(dir, "A.json"), `{"version":2,"record":7}`)
	must(t, os.Remove(block))
	if n, e := d.DeleteMany(prices, []string{"A", "B", "A"}); e != nil || n != 2 {
		t.Fatal(n, e)
	}
	must(t, d.Close())
	d = opened(t, s, basket())
	path := filepath.Join(root, "basket.json")
	must(t, os.Mkdir(path, 0700))
	if d.Put(prices, "C", Value("9")) == nil || events != 4 || read(t, d, "C") != "" {
		t.Fatal("uncommitted write")
	}
	must(t, os.Remove(path))
	must(t, d.Put(prices, "C", Value("10")))
	if read(t, d, "C") != "10" {
		t.Fatal("failed write blocked the next one")
	}
}
func TestSerialClose(t *testing.T) {
	s, _ := shop(t)
	d := opened(t, s, basket())
	must(t, d.Put(prices, "A", Value("0")))
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			_, e := d.Update(prices, "A", func(v Value) (Value, error) { i, e := strconv.Atoi(string(v)); return Value(strconv.Itoa(i + 1)), e })
			if e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	entered, release, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	wg.Go(func() {
		_, e := d.Update(prices, "A", func(v Value) (Value, error) { close(entered); <-release; return v, nil })
		if e != nil {
			t.Error(e)
		}
	})
	<-entered
	wg.Go(func() {
		if e := d.Close(); e != nil {
			t.Error(e)
		}
		close(closed)
	})
	select {
	case <-closed:
		t.Fatal("did not drain")
	default:
	}
	close(release)
	wg.Wait()
	if e := d.Put(prices, "B", Value("1")); !errors.Is(e, ErrClosed) {
		t.Fatal(e)
	}
	if read(t, opened(t, s, basket()), "A") != "16" {
		t.Fatal("lost update")
	}
}
func TestRoutes(t *testing.T) {
	s, _ := shop(t)
	spec := basket()
	spec.Name = "routed"
	if _, e := s.Domains.Open(spec); !errors.Is(e, ErrBackend) {
		t.Fatal(e)
	}
	off, e := s.Register("other", nil)
	must(t, e)
	if _, e = s.Register("other", nil); !errors.Is(e, ErrDuplicate) {
		t.Fatal(e)
	}
	if _, e = s.Domains.Open(spec); !errors.Is(e, ErrFacet) {
		t.Fatal(e)
	}
	off()
	b, e := s.Backend("json")
	must(t, e)
	_, e = s.Register("other", b)
	must(t, e)
	off()
	opened(t, s, spec)
	if _, e = s.Mount("domain", s.Domains); !errors.Is(e, ErrMounted) {
		t.Fatal(e)
	}
	if _, e = s.Form("absent"); !errors.Is(e, ErrForm) {
		t.Fatal(e)
	}
}
