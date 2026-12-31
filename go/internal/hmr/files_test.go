package hmr

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal("fixture failed")
	}
}
func same(t *testing.T, a, b any) {
	t.Helper()
	if !reflect.DeepEqual(a, b) {
		t.Fatal("unexpected result")
	}
}
func write(t *testing.T, path, text string, ms int64) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0700))
	must(t, os.WriteFile(path, []byte(text), 0600))
	at := time.UnixMilli(ms)
	must(t, os.Chtimes(path, at, at))
}
func source(t *testing.T) (*ModuleFiles, string, []string) {
	p := filepath.Join(t.TempDir(), "item.mjs")
	return NewModuleFiles(), p, []string{p}
}
func TestHMRClock(t *testing.T) {
	dir := t.TempDir()
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, dir)
	}
	if delta := time.Since(FileTime()); delta.Abs() > 10*time.Second {
		t.Fatal("marker clock")
	}
	entries, e := os.ReadDir(dir)
	must(t, e)
	if len(entries) != 0 {
		t.Fatal("left clock marker")
	}
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, filepath.Join(dir, "absent"))
	}
	if time.Since(FileTime()).Abs() > time.Second {
		t.Fatal("missing clock fallback")
	}
}
func TestHMRSnapshot(t *testing.T) {
	f, p, paths := source(t)
	write(t, p, "stock", 9000)
	f.Observe(paths, Observation{At: time.UnixMilli(10000)})
	same(t, len(f.Compare(paths).Stale), 0)
	write(t, p, "new stock", 9000)
	c := f.Compare(paths)
	same(t, c.Stale, paths)
	f.Observe(paths, Observation{Seen: c.Seen, At: time.UnixMilli(12000)})
	same(t, len(f.Compare(paths).Stale), 0)
	must(t, os.Remove(p))
	same(t, f.Compare(paths).Stale, paths)
	write(t, p, "same size", 9000)
	f.Refresh(paths)
	same(t, len(f.Compare(paths).Stale), 0)
	write(t, p+".next", "same size", 9000)
	must(t, os.Rename(p+".next", p))
	same(t, f.Compare(paths).Stale, paths)
}
func TestHMRRace(t *testing.T) {
	f, p, paths := source(t)
	f.Observe(nil, Observation{At: time.UnixMilli(10000)})
	write(t, p, "stock", 7999)
	same(t, len(f.Compare(paths).Stale), 0)
	write(t, p, "stock", 8000)
	same(t, f.Compare(paths).Stale, paths)
	write(t, p, "stock", 13000)
	f.Observe(paths, Observation{At: time.UnixMilli(12000)})
	same(t, f.Compare(paths).Stale, paths)
	f.Refresh(paths)
	write(t, p, "stock", 14000)
	seen := f.Compare(paths).Seen
	write(t, p, "stock", 15000)
	f.Observe(paths, Observation{Seen: seen, At: time.UnixMilli(14000)})
	same(t, f.Compare(paths).Stale, paths)
}
func TestHMRRetained(t *testing.T) {
	f, p, paths := source(t)
	write(t, p, "stock", 8000)
	f.Observe(paths, Observation{At: time.UnixMilli(9000)})
	write(t, p, "stock", 10000)
	c := f.Compare(paths)
	f.Observe(paths, Observation{Seen: c.Seen, Retained: map[string]bool{p: true}, At: time.UnixMilli(14000)})
	same(t, f.Compare(paths).Stale, paths)
	f.Observe(nil, Observation{At: time.UnixMilli(15000)})
	same(t, len(f.Compare(paths).Stale), 0)
}
func TestHMRResolve(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "profile")
	linked := filepath.Join(base, "linked")
	scope := filepath.Join(dir, "node_modules", "@stock")
	must(t, os.MkdirAll(scope, 0700))
	write(t, filepath.Join(linked, "package.json"), "{}", 8000)
	write(t, filepath.Join(dir, "package.json"), "{}", 8000)
	must(t, os.Symlink(linked, filepath.Join(scope, "store")))
	roots, e := ProfileRoots(dir)
	must(t, e)
	resolved, e := filepath.EvalSymlinks(linked)
	must(t, e)
	if len(roots) != 2 || !slices.Contains(roots, resolved) {
		t.Fatal("missing linked package")
	}
	nested := filepath.Join(resolved, "nested")
	write(t, filepath.Join(nested, "package.json"), "{}", 8000)
	same(t, PackageManifests(filepath.Join(nested, "name.js"), roots), []string{filepath.Join(nested, "package.json"), filepath.Join(resolved, "package.json")})
	same(t, len(PackageManifests(filepath.Join(base, "linked-new", "item"), roots)), 0)
}
