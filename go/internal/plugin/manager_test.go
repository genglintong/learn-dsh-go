package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"dsh-lesson/internal/profile"
	"go.yaml.in/yaml/v3"
)

type demoProfile struct {
	t         *testing.T
	dir, path string
	manager   *Manager
	events    []Operation
}

func demoManager(t *testing.T, options ...func(*ProfileOptions)) *demoProfile {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "profile")
	q := &demoProfile{t: t, dir: dir, path: filepath.Join(dir, profile.PatchFile)}
	anchor := filepath.Join(root, "package.json")
	put(t, anchor, `{"name":"demo","dependencies":{}}`)
	put(t, filepath.Join(dir, "package.json"), `{"name":"dsh-profile-test","private":true,"dependencies":{"extra":"1.0.0"},"dsh":{"profile":{"bundles":["core","extra"]}}}`)
	put(t, q.path, "# basket\n[]\n")
	for name, rows := range map[string]string{"core": `[{"id":"manager","name":"cordis:manager"}]`, "extra": `[{"id":"managed","name":"./plugin.mjs"}]`} {
		path := filepath.Join(dir, "node_modules", name)
		put(t, filepath.Join(path, "package.json"), `{"name":"`+name+`","version":"1.0.0","dsh":{"bundle":{"patch":"./cordis.patch.yml"}}}`)
		put(t, filepath.Join(path, profile.PatchFile), `[{"insert":`+rows+`}]`)
	}
	opts := ProfileOptions{Dir: dir, Anchor: anchor, OwnerEntryID: "include:manager", Report: func(op Operation) { q.events = append(q.events, op) }}
	for _, modify := range options {
		modify(&opts)
	}
	m, e := OpenManager(opts)
	must(t, e)
	q.manager = m
	t.Cleanup(m.Close)
	return q
}
func (q *demoProfile) read() string {
	b, e := os.ReadFile(q.path)
	must(q.t, e)
	return string(b)
}
func (q *demoProfile) patches() []Fields {
	var got []Fields
	must(q.t, yaml.Unmarshal([]byte(q.read()), &got))
	return got
}
func (q *demoProfile) plugin() LiveEntry {
	items, e := q.manager.ListPlugins()
	must(q.t, e)
	for _, v := range items {
		if v.EntryID == "include:managed" {
			return v
		}
	}
	q.t.Fatal("managed live row missing")
	return LiveEntry{}
}
func (q *demoProfile) bundle(name string) BundleRecord {
	items, e := q.manager.ListBundles()
	must(q.t, e)
	for _, v := range items {
		if v.Name == name {
			return v
		}
	}
	q.t.Fatal("bundle missing")
	return BundleRecord{}
}
func (q *demoProfile) result(r Change, e error) Change { q.t.Helper(); must(q.t, e); return r }
func (q *demoProfile) toggle(enabled bool) Change {
	q.t.Helper()
	return q.result(q.manager.SetPluginEnabled(q.t.Context(), "include:managed", enabled))
}
func (q *demoProfile) selectExtra(enabled bool) Change {
	q.t.Helper()
	return q.result(q.manager.SetBundleEnabled(q.t.Context(), "extra", enabled))
}
func (q *demoProfile) check(r Change, changed bool, code string) {
	q.t.Helper()
	if r.Changed != changed {
		q.t.Fatalf("unexpected disk change, stage %s, application %s", r.Stage, r.Application)
	}
	if code == "" {
		if r.Application != "restart-required" || r.RestartReason != "no-hmr" || r.Error != nil {
			q.t.Fatalf("expected restart, got %s (%v)", r.Application, r.Error)
		}
	} else if r.Application != "failed" || r.RestartReason != "" || r.Error == nil || r.Error.Code != code {
		q.t.Fatalf("expected %s, got %s (%v)", code, r.Application, r.Error)
	}
}
func TestPluginProfileToggle(t *testing.T) {
	q := demoManager(t)
	same(t, q.plugin().PatchID, "managed")
	q.check(q.toggle(true), false, "")
	q.check(q.toggle(false), true, "")
	same(t, q.patches(), []Fields{{"id": "managed", "disabled": true}})
	same(t, q.plugin().Enabled, true)
	q.check(q.toggle(false), false, "")
	q.check(q.toggle(true), true, "")
	same(t, q.patches(), []Fields{})
	same(t, strings.Contains(q.read(), "basket"), true)
}
func TestPluginProfilePreserve(t *testing.T) {
	q := demoManager(t)
	put(t, q.path, "# merchant\n- id: managed\n  config: { price: 3 }\n- id: other\n  disabled: false\n")
	q.check(q.toggle(false), true, "")
	q.check(q.toggle(true), true, "")
	same(t, q.patches(), []Fields{{"id": "managed", "config": Fields{"price": 3}, "disabled": false}, {"id": "other", "disabled": false}})
	same(t, strings.Contains(q.read(), "merchant"), true)
}
func TestPluginProfileInherited(t *testing.T) {
	q := demoManager(t)
	put(t, q.path, "- id: managed\n  disabled: true\n# customer\n- id: managed\n  disabled: false\n")
	q.check(q.toggle(false), true, "")
	same(t, q.patches(), []Fields{{"id": "managed", "disabled": true}})
	same(t, strings.Contains(q.read(), "customer"), true)
	put(t, q.path, "- id: managed\n  name: other\n  disabled: true\n")
	q.check(q.toggle(false), true, "")
	same(t, q.patches(), []Fields{{"id": "managed", "name": "other", "disabled": true}, {"id": "managed", "disabled": true}})
}
func TestPluginProfileProtected(t *testing.T) {
	q := demoManager(t)
	for id, err := range map[string]string{"missing": "unknown-plugin", "include": "unaddressable", "include:manager": "management-required"} {
		q.check(q.result(q.manager.SetPluginEnabled(t.Context(), id, false)), false, err)
	}
	q.check(q.result(q.manager.SetBundleEnabled(t.Context(), "core", false)), false, "management-required")
	same(t, q.patches(), []Fields{})
}
func TestPluginProfileRows(t *testing.T) {
	q := demoManager(t)
	a, b := q.bundle("extra"), q.bundle("core")
	same(t, []any{a.Name, a.Installed, a.Enabled, a.Removable, a.Availability, a.Update}, []any{"extra", true, true, true, "profile", "registry"})
	same(t, a.Rows, []BundleRow{{"managed", "./plugin.mjs", "include:managed"}})
	same(t, []any{b.Installed, b.Removable, b.ReadOnlyReason}, []any{false, false, "management-required"})
	put(t, filepath.Join(q.dir, "node_modules", "extra", profile.PatchFile), `[{"insert":[{"id":"managed","name":"./plugin.mjs"},{"id":"shelf","name":"cordis:group","group":true,"config":[{"id":"inside","name":"cordis:item"}]}]},{"id":"base","disabled":true},{"id":"base","disabled":false},{"id":"managed","disabled":true}]`)
	r := q.bundle("extra")
	same(t, len(r.Rows), 2)
	same(t, r.Rows[1].RowID, "inside")
	same(t, r.Overrides, []string{"base"})
}
func TestPluginProfileSelect(t *testing.T) {
	q := demoManager(t)
	q.check(q.selectExtra(false), true, "")
	same(t, q.bundle("extra").Enabled, false)
	same(t, q.plugin().ReadOnlyReason, "unaddressable")
	q.check(q.selectExtra(false), false, "")
	q.check(q.selectExtra(true), true, "")
	same(t, q.plugin().PatchID, "managed")
	profile, e := q.manager.manifest()
	must(t, e)
	same(t, profile.selected, []string{"core", "extra"})
}
func TestPluginProfileVersion(t *testing.T) {
	q := demoManager(t)
	put(t, filepath.Join(q.dir, "node_modules", "extra", "package.json"), `{"name":"extra","version":"1.0.0","engines":{"dsh":">=7.0.0"},"dsh":{"bundle":{"patch":"./cordis.patch.yml"}}}`)
	same(t, q.bundle("extra").Error, &Fault{"incompatible-version"})
	q.check(q.selectExtra(false), true, "")
	q.check(q.selectExtra(true), false, "incompatible-version")
	allow := func(enable, risk bool) Change {
		return q.result(q.manager.SetVersionExemption(t.Context(), "extra@1.0.0", RuntimeVersion, enable, risk))
	}
	q.check(allow(true, false), false, "operation-error")
	q.check(allow(true, true), true, "")
	q.check(q.selectExtra(true), true, "")
	if q.bundle("extra").Error != nil {
		t.Fatal("missing exemption")
	}
	same(t, q.manager.ListVersionExemptions().Exemptions, map[string][]string{"extra@1.0.0": {RuntimeVersion}})
	q.check(allow(false, false), true, "")
}
func TestPluginProfileRemoval(t *testing.T) {
	q := demoManager(t)
	remove := func(name string) Change { return q.result(q.manager.RemoveBundle(t.Context(), name)) }
	q.check(remove("core"), false, "not-removable")
	q.check(remove("extra"), false, "stop-profile")
	q.check(q.selectExtra(false), true, "")
	q.check(remove("extra"), false, "stop-profile")
	same(t, q.bundle("extra").Installed, true)
}
func TestPluginProfileOperation(t *testing.T) {
	q := demoManager(t)
	q.toggle(false)
	q.result(q.manager.SetPluginEnabled(t.Context(), "/private-input.mov", false))
	q.selectExtra(false)
	ev := q.events
	same(t, len(ev), 6)
	for i := 0; i < 6; i += 2 {
		same(t, ev[i].ID, ev[i+1].ID)
		same(t, ev[i].Phase, "started")
		same(t, ev[i+1].Phase, "settled")
	}
	same(t, *ev[0].Target, "include:managed")
	if ev[2].Target != nil || ev[3].Target != nil {
		t.Fatal("input cannot be used as a diagnostic target")
	}
	same(t, ev[3].ErrorCode, "unknown-plugin")
	same(t, ev[5].Version, "1.0.0")
	raw, e := json.Marshal(ev)
	must(t, e)
	same(t, strings.Contains(string(raw), "private-input"), false)
}
func TestPluginProfileBoundary(t *testing.T) {
	q := demoManager(t)
	outside := filepath.Join(q.dir, "..", "outside")
	put(t, outside, "[]\n")
	pkg := filepath.Join(q.dir, "node_modules", "extra")
	if e := os.Symlink(outside, filepath.Join(pkg, "outside.yml")); e != nil && runtime.GOOS != "windows" {
		t.Fatal("symlink")
	}
	put(t, filepath.Join(pkg, "package.json"), `{"name":"extra","version":"1.0.0","dsh":{"bundle":{"patch":"outside.yml"}}}`)
	q.check(q.selectExtra(true), false, "operation-error")
	same(t, len(q.bundle("extra").Rows), 0)
	items, e := q.manager.ListPublicBundles()
	must(t, e)
	raw, e := json.Marshal(items)
	must(t, e)
	same(t, strings.Contains(string(raw), q.dir), false)
}
func TestPluginProfileSnapshot(t *testing.T) {
	q := demoManager(t)
	rows, e := q.manager.ListPlugins()
	must(t, e)
	rows[1].Enabled = false
	rows, e = q.manager.ListPlugins()
	must(t, e)
	same(t, rows[1].Enabled, true)
	a := q.bundle("extra")
	a.Rows[0].ModuleName = "changed"
	same(t, q.bundle("extra").Rows[0].ModuleName, "./plugin.mjs")
	b, e := q.manager.ListPublicBundles()
	must(t, e)
	raw, e := json.Marshal(b)
	must(t, e)
	for _, bad := range []string{"plugin.mjs", "node_modules"} {
		same(t, strings.Contains(string(raw), bad), false)
	}
}
func TestProfileInUse(t *testing.T) {
	calls := 0
	q := demoManager(t, func(o *ProfileOptions) {
		o.Remove = func(context.Context, string) error { calls++; return nil }
		o.Reconcile = func(ctx context.Context, rows []Fields, keys []string) (Reload, error) {
			return Reload{RestartReason: "busy"}, nil
		}
	})
	r := q.result(q.manager.RemoveBundle(t.Context(), "extra"))
	same(t, r.Changed, true)
	same(t, r.Error, &Fault{"bundle-in-use"})
	same(t, calls, 0)
	s, e := q.manager.manifest()
	must(t, e)
	same(t, slices.Contains(s.selected, "extra"), false)
}
