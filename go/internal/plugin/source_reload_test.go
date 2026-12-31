package plugin

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sourceDemo(t *testing.T, method string) *liveFixture {
	t.Helper()
	demo := demoManager(t)
	f := &liveFixture{demoProfile: demo, entry: filepath.Join(demo.dir, "plugin.mjs"), price: filepath.Join(demo.dir, "second.mjs")}
	put(t, f.entry, "1")
	put(t, f.price, "a")
	definition := func(path string) LiveModule {
		return LiveModule{File: path, Prepare: func(ctx context.Context) (Start, error) {
			raw, e := os.ReadFile(path)
			if e != nil {
				return nil, e
			}
			v := string(raw)
			if v == "import" {
				return nil, ErrManifest
			}
			return func(ctx context.Context, row Fields) (Stop, error) {
				if v == "activate" {
					return nil, ErrUnavailable
				}
				f.record("start" + v)
				return func(context.Context) error { f.record("stop" + v); return nil }, nil
			}, nil
		}}
	}
	if method == "Batch" {
		put(t, f.path, `[{"insert":[{"id":"sibling","name":"./second.mjs"}]}]`)
	}
	must(t, f.manager.EnableHotReload(t.Context(), HotOptions{
		WatchSources: method == "Watch", Interval: 15 * time.Millisecond, Modules: map[string]LiveModule{
			"./plugin.mjs": definition(f.entry), "./second.mjs": definition(f.price),
		},
	}))
	return f
}
func (f *liveFixture) changeFile(version string, fail bool, files ...string) {
	f.t.Helper()
	put(f.t, f.entry, version)
	if len(files) == 0 {
		files = []string{f.entry}
	}
	err := f.manager.ReplaceSources(f.t.Context(), files...)
	if (err != nil) != fail {
		f.t.Fatal("unexpected source result")
	}
}
func TestSourceCommit(t *testing.T) {
	f := sourceDemo(t, "Commit")
	f.changeFile("2", false)
	f.expect("start1", "stop1", "start2")
	if !f.manager.ModuleActive("./plugin.mjs") {
		t.Fatal("lost registered module")
	}
}
func TestSourceImport(t *testing.T) {
	f := sourceDemo(t, "Import")
	f.changeFile("import", true)
	f.expect("start1")
}
func TestSourceActivation(t *testing.T) {
	f := sourceDemo(t, "Activation")
	f.changeFile("activate", true)
	f.expect("start1", "stop1", "start1")
}
func TestSourceRetry(t *testing.T) {
	f := sourceDemo(t, "Retry")
	f.changeFile("2", false)
	f.changeFile("import", true)
	f.changeFile("activate", true)
	f.changeFile("3", false)
	f.expect("start1", "stop1", "start2", "stop2", "start2", "stop2", "start3")
	if !f.manager.ModuleActive("./plugin.mjs") {
		t.Fatal("retry failed")
	}
}
func TestSourceSeparate(t *testing.T) {
	f := sourceDemo(t, "Separate")
	f.changeFile("2", false, f.price)
	f.expect("start1")
}
func TestSourceWatch(t *testing.T) {
	f := sourceDemo(t, "Watch")
	put(t, f.entry+".next", "2")
	must(t, os.Rename(f.entry+".next", f.entry))
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		f.mu.Lock()
		n := len(f.trace)
		f.mu.Unlock()
		if n >= 3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	f.expect("start1", "stop1", "start2")
}
func TestSourceBatch(t *testing.T) {
	f := sourceDemo(t, "Batch")
	put(t, f.price, "import")
	f.changeFile("2", true, f.entry, f.price)
	f.expect("start1", "starta")
	put(t, f.price, "activate")
	f.changeFile("2", true, f.entry, f.price)
	f.expect("start1", "starta", "stop1", "start2", "stopa", "stop2", "start1", "starta")
	if !f.manager.ModuleActive("./plugin.mjs") || !f.manager.ModuleActive("./second.mjs") {
		t.Fatal("partial restoration")
	}
}
func TestSourceLate(t *testing.T) {
	f := sourceDemo(t, "Late")
	same(t, f.toggle(false).Application, "applied")
	f.changeFile("2", false)
	f.expect("start1", "stop1")
}
