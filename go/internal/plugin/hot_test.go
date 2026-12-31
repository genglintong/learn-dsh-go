package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"dsh-lesson/internal/hmr"
)

type liveFixture struct {
	*demoProfile
	entry, price string
	mu           sync.Mutex
	trace        []string
}

func (f *liveFixture) record(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trace = append(f.trace, s)
}
func (f *liveFixture) expect(want ...string) {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if !reflect.DeepEqual(f.trace, want) {
		f.t.Fatal("unexpected activation sequence", f.trace)
	}
}
func liveDemo(t *testing.T, name string) *liveFixture {
	t.Helper()
	demo := demoManager(t)
	base := filepath.Join(demo.dir, "node_modules", "extra")
	f := &liveFixture{demoProfile: demo, entry: filepath.Join(base, "plugin.mjs"), price: filepath.Join(base, "price.mjs")}
	put(t, f.entry, "v1")
	start := func(ctx context.Context, _ Fields) (Stop, error) {
		if name == "Reentrant" {
			if _, e := f.manager.RefreshProfile(ctx); !errors.Is(e, hmr.ErrNested) {
				return nil, ErrUnavailable
			}
		}
		b, e := os.ReadFile(f.entry)
		if e != nil {
			return nil, e
		}
		var prefix, n string
		switch string(b) {
		case "v1":
			prefix, n = "start", "1"
		case "version-2":
			prefix, n = "start", "2"
		case "use-price":
			v, e := os.ReadFile(f.price)
			if e != nil {
				return nil, e
			}
			prefix, n = "price", string(v)
		default:
			return nil, ErrManifest
		}
		f.record(prefix + n)
		return func(context.Context) error { f.record("stop" + n); return nil }, nil
	}
	mod := LiveModule{File: f.entry, Start: start, Host: name == "Host"}
	if name == "Link" {
		mod.Dependencies = []string{f.price}
	}
	must(t, f.manager.EnableHotReload(t.Context(), HotOptions{
		Watch: name == "External", Interval: 15 * time.Millisecond,
		Modules: map[string]LiveModule{"./plugin.mjs": mod, "./absent.mjs": {Start: func(context.Context, Fields) (Stop, error) { return nil, ErrManifest }}},
	}))
	f.expect("start1")
	return f
}
func (f *liveFixture) clean() {
	f.t.Helper()
	r, e := f.manager.RefreshProfile(f.t.Context())
	must(f.t, e)
	if r.RestartReason != "" || len(r.Warnings) > 0 || len(r.Pending) > 0 {
		f.t.Fatal("unexpected pending state")
	}
}
func TestLiveToggle(t *testing.T) {
	f := liveDemo(t, "Toggle")
	for _, on := range []bool{false, true} {
		r := f.toggle(on)
		if !r.Changed || r.Application != "applied" || r.RestartReason != "" || f.plugin().Enabled != on || f.manager.ModuleActive("./plugin.mjs") != on {
			t.Fatal("did not update the live row")
		}
	}
	f.expect("start1", "stop1", "start1")
}
func TestLiveReplace(t *testing.T) {
	f := liveDemo(t, "Replace")
	put(t, f.entry, "version-2")
	f.clean()
	f.clean()
	f.expect("start1", "stop1", "start2")
}
func TestLiveLink(t *testing.T) {
	f := liveDemo(t, "Link")
	put(t, f.price, "7")
	put(t, f.entry, "use-price")
	f.clean()
	put(t, f.price, "12")
	f.clean()
	f.clean()
	f.expect("start1", "stop1", "price7", "stop7", "price12")
}
func TestLiveExternal(t *testing.T) {
	f := liveDemo(t, "External")
	for _, on := range []bool{false, true} {
		content := "[]\n"
		if !on {
			content = "- id: managed\n  disabled: true\n"
		}
		put(t, f.path+".next", content)
		must(t, os.Rename(f.path+".next", f.path))
		limit := time.Now().Add(4 * time.Second)
		for f.manager.ModuleActive("./plugin.mjs") != on {
			if time.Now().After(limit) {
				t.Fatal("missing profile change")
			}
			time.Sleep(15 * time.Millisecond)
		}
	}
	f.expect("start1", "stop1", "start1")
}
func TestLiveDrop(t *testing.T) {
	f := liveDemo(t, "Drop")
	for _, on := range []bool{false, true} {
		bundles := "\"core\""
		if on {
			bundles += ",\"extra\""
		}
		put(t, filepath.Join(f.dir, "package.json"), `{"name":"dsh-profile-test","private":true,"dependencies":{"extra":"1.0.0"},"dsh":{"profile":{"bundles":[`+bundles+`]}}}`)
		f.clean()
		if f.manager.ModuleActive("./plugin.mjs") != on {
			t.Fatal("bundle selection mismatch")
		}
	}
	f.expect("start1", "stop1", "start1")
}
func TestLiveBroken(t *testing.T) {
	f := liveDemo(t, "Broken")
	put(t, f.entry, "throw")
	if _, e := f.manager.RefreshProfile(t.Context()); e == nil || !f.plugin().Enabled || f.plugin().FiberPhase == "active" {
		t.Fatal("replacement should fail and stop")
	}
	put(t, f.entry, "version-2")
	f.clean()
	if !f.manager.ModuleActive("./plugin.mjs") {
		t.Fatal("missing activation")
	}
	f.expect("start1", "stop1", "start2")
}
func TestLiveRequired(t *testing.T) {
	f := liveDemo(t, "Required")
	put(t, f.path, `[{"insert":[{"id":"other","name":"./absent.mjs"}]}]`)
	if _, e := f.manager.RefreshProfile(t.Context()); e == nil {
		t.Fatal("new problem silently ignored")
	}
	r, e := f.manager.RefreshProfile(t.Context())
	must(t, e)
	same(t, len(r.Warnings), 1)
	if _, e = f.manager.RefreshProfile(t.Context(), "other"); e == nil {
		t.Fatal("required row silently ignored")
	}
	if strings.Contains(r.Warnings[0], f.dir) {
		t.Fatal("private directory exposed")
	}
	f.expect("start1")
}
func TestLiveHost(t *testing.T) {
	f := liveDemo(t, "Host")
	put(t, f.entry, "version-2")
	for range 2 {
		r, e := f.manager.RefreshProfile(t.Context())
		must(t, e)
		if len(r.Pending) != 1 || r.Pending[0].Reason != "host-module" {
			t.Fatal("old module must stay pending")
		}
	}
	f.expect("start1")
}
func TestLiveMoved(t *testing.T) {
	f := liveDemo(t, "Moved")
	next := filepath.Join(filepath.Dir(f.dir), "node_modules", "extra")
	must(t, os.MkdirAll(filepath.Dir(next), 0700))
	must(t, os.Rename(filepath.Dir(f.entry), next))
	r, e := f.manager.RefreshProfile(t.Context())
	must(t, e)
	same(t, r.RestartReason, "package-moved")
	f.expect("start1")
}
func TestLiveReentrant(t *testing.T) {
	f := liveDemo(t, "Reentrant")
	same(t, f.toggle(false).Application, "applied")
	same(t, f.toggle(true).Application, "applied")
	f.expect("start1", "stop1", "start1")
}
