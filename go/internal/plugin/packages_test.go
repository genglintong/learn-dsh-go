package plugin

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const mockMirror = "https://mirror.example.org/"

type packageDemo struct {
	*demoProfile
	mu    sync.Mutex
	steps []PackageProgress
}

func packageHost(t *testing.T, options ...func(*ProfileOptions)) *packageDemo {
	t.Helper()
	node, e := exec.LookPath("node")
	if e != nil {
		t.Skip("offline package process needs Node")
	}
	script, e := filepath.Abs("../../../tests/plugin-offline.mjs")
	must(t, e)
	d := &packageDemo{}
	d.demoProfile = demoManager(t, append([]func(*ProfileOptions){func(o *ProfileOptions) {
		report := o.Report
		o.Report = func(v Operation) { d.mu.Lock(); defer d.mu.Unlock(); report(v) }
		o.Packages = &PackageOptions{Command: node, Args: []string{script}, Fallbacks: []string{mockMirror}, ListLimit: 3, Concurrency: 2, Progress: func(p PackageProgress) {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.steps = append(d.steps, p)
		}}
	}}, options...)...)
	put(t, d.manager.userFile(".test-package-dir"), "ok")
	return d
}
func (q *packageDemo) file(name string) string {
	b, e := os.ReadFile(filepath.Join(q.dir, name))
	must(q.t, e)
	return string(b)
}
func (q *packageDemo) calls() string {
	b, _ := os.ReadFile(q.manager.userFile(".test-calls"))
	return string(b)
}
func (q *packageDemo) selected(name string) bool {
	v, e := q.manager.manifest()
	must(q.t, e)
	return slices.Contains(v.selected, name)
}
func (q *packageDemo) installed(name string) string {
	v, e := q.manager.manifest()
	must(q.t, e)
	return text(object(v.data["dependencies"])[name])
}
func (q *packageDemo) run(name string, opts ...InstallOptions) Change {
	q.t.Helper()
	var input InstallOptions
	if len(opts) > 0 {
		input = opts[0]
	}
	return q.result(q.manager.InstallBundle(q.t.Context(), name, input))
}
func (q *packageDemo) begin(name string) <-chan Change {
	q.t.Helper()
	out := make(chan Change, 1)
	go func() {
		r, e := q.manager.InstallBundle(q.t.Context(), name, InstallOptions{RequestID: "run"})
		if e != nil {
			q.t.Error("install failed unexpectedly")
		}
		out <- r
	}()
	for i := 0; i < 300; i++ {
		if _, e := os.Stat(q.manager.userFile(".test-entered")); e == nil {
			return out
		}
		time.Sleep(20 * time.Millisecond)
	}
	q.t.Fatal("install never started")
	return nil
}
func (q *packageDemo) expect(steps ...string) {
	q.t.Helper()
	q.mu.Lock()
	defer q.mu.Unlock()
	var actual []string
	for _, p := range q.steps {
		if p.Phase != "" {
			actual = append(actual, p.Phase)
		} else {
			actual = append(actual, p.Step)
		}
	}
	same(q.t, actual, steps)
}
func (q *packageDemo) inspect(name string, registry ...*string) Fields {
	q.t.Helper()
	v, e := q.manager.Inspect(q.t.Context(), name, registry...)
	must(q.t, e)
	return v
}
func TestPluginPackagesRegistry(t *testing.T) {
	q := packageHost(t)
	r, e := q.manager.Registries(t.Context())
	must(t, e)
	home := OfficialRegistry
	same(t, r, Registries{Resolved: &home, Fallbacks: []string{mockMirror}})
	same(t, q.inspect("extra")["problem"], "already-installed")
	same(t, q.inspect("bad spec")["problem"], "invalid-spec")
	same(t, strings.Contains(q.calls(), "view "), false)
}
func TestPluginPackagesInspect(t *testing.T) {
	q := packageHost(t)
	r := q.inspect("many")
	same(t, r["name"], "many")
	same(t, r["version"], "1.0.0")
	same(t, r["bundle"], true)
	same(t, q.inspect("ordinary")["problem"], "not-a-bundle")
	same(t, q.inspect("invalid")["problem"], "unknown")
}
func TestPluginPackagesOrigins(t *testing.T) {
	q := packageHost(t)
	folder := q.manager.userFile("local")
	same(t, q.inspect("file:" + folder)["problem"], "not-a-package")
	put(t, filepath.Join(folder, "package.json"), `{"name":"local","version":"1.0.0","dsh":{"bundle":{"patch":"rows.yml"}}}`)
	r := q.inspect("file:" + folder)
	same(t, r["name"], "local")
	same(t, r["bundle"], true)
	r = q.inspect("https://download.example.org/fruit.tgz")
	same(t, r["host"], "download.example.org")
	same(t, r["bundle"], nil)
	same(t, q.inspect("github:demo/fruit")["host"], "github.com")
}
func TestPluginPackagesLookup(t *testing.T) {
	q := packageHost(t)
	same(t, q.inspect("retry")["registry"], mockMirror)
	r := q.inspect("missing")
	same(t, r["problem"], "not-found")
	same(t, r["registries"], []any{nil, mockMirror})
	custom := "https://custom.example.org/"
	same(t, q.inspect("missing", &custom)["registries"], []any{custom})
}
func TestPluginPackagesVersions(t *testing.T) {
	q := packageHost(t)
	v, e := q.manager.ListVersions(t.Context(), "extra")
	must(t, e)
	same(t, v.Status, "listed")
	same(t, v.Installed, "1.0.0")
	same(t, v.Omitted, 1)
	same(t, len(v.Versions), 3)
	for i, n := range []string{"3.0.0", "2.0.0", "1.2.0"} {
		ver := v.Versions[i]
		same(t, ver.Bundle, true)
		same(t, ver.Version, n)
		same(t, ver.Incompatible != nil, i == 0)
	}
	same(t, v.Versions[1].Tags, []string{"latest"})
	v, e = q.manager.ListVersions(t.Context(), "core")
	must(t, e)
	same(t, v.Problem, "not-updatable")
}
func TestPluginPackagesInstall(t *testing.T) {
	q := packageHost(t)
	r := q.run("fruit", InstallOptions{RequestID: "run"})
	q.check(r, true, "")
	same(t, r.Bundle, "fruit")
	same(t, r.Version, "1.0.0")
	same(t, r.Stage, "enable")
	same(t, r.Registries, []*string{nil})
	same(t, q.selected("fruit"), true)
	q.expect("installing", "applying")
	same(t, len(q.events), 2)
	same(t, q.events[1].Version, "1.0.0")
	v, e := q.manager.WaitForInstall(t.Context(), "run")
	must(t, e)
	if v != nil {
		t.Fatal("settled install still live")
	}
	same(t, q.manager.CancelInstall(t.Context(), "run"), "not-running")
}
func TestPluginPackagesDisabled(t *testing.T) {
	q := packageHost(t)
	enabled := false
	q.check(q.run("fruit", InstallOptions{Enabled: &enabled}), true, "")
	same(t, q.selected("fruit"), false)
	same(t, q.installed("fruit"), "1.0.0")
	same(t, q.bundle("fruit").Installed, true)
}
func TestPluginPackagesFallback(t *testing.T) {
	q := packageHost(t)
	r := q.run("retry", InstallOptions{RequestID: "run"})
	q.check(r, true, "")
	m := mockMirror
	same(t, r.Registries, []*string{nil, &m})
	same(t, r.FailedAt, "")
	same(t, q.installed("leak"), "")
	q.expect("installing", "installing", "applying")
	same(t, q.steps[1].Attempt.Index, 2)
	same(t, q.steps[1].Attempt.Total, 2)
}
func TestPluginPackagesRestore(t *testing.T) {
	q := packageHost(t)
	saved := q.file("package.json")
	put(t, q.manager.userFile("pnpm-lock.yaml"), "saved")
	r := q.run("fail")
	q.check(r, false, "operation-error")
	same(t, r.PackageResult.Kind, "disk-full")
	same(t, r.Registries, []*string{nil})
	same(t, q.file("package.json"), saved)
	same(t, q.file("pnpm-lock.yaml"), "saved")
	q.check(q.run("multi"), false, "ambiguous-install")
	same(t, q.file("package.json"), saved)
}
func TestPluginPackagesPreflight(t *testing.T) {
	q := packageHost(t)
	q.check(q.run("incompatible"), false, "incompatible-version")
	same(t, strings.Contains(q.calls(), "add "), false)
	q.check(q.result(q.manager.SetVersionExemption(t.Context(), "incompatible@1.0.0", RuntimeVersion, true, true)), true, "")
	q.check(q.run("incompatible"), true, "")
}
func TestPluginPackagesIdentity(t *testing.T) {
	q := packageHost(t)
	q.check(q.run("wrong", InstallOptions{Expected: &PackageIdentity{"wrong", "1.0.0"}}), false, "unexpected-package")
	same(t, q.file(".test-repaired"), "--config.lockfile=false")
	same(t, q.installed("wrong"), "")
}
func TestPluginPackagesRepair(t *testing.T) {
	q := packageHost(t)
	put(t, q.manager.userFile("pnpm-lock.yaml"), "earlier")
	q.check(q.run("late"), false, "incompatible-version")
	same(t, q.file("pnpm-lock.yaml"), "earlier")
	same(t, q.file(".test-repaired"), "--frozen-lockfile")
}
func TestPluginPackagesApproval(t *testing.T) {
	q := packageHost(t)
	r := q.run("build")
	q.check(r, true, "operation-error")
	same(t, r.PendingBuilds, []string{"fruit"})
	q.check(q.run("build", InstallOptions{ApprovedBuilds: []string{"unknown"}}), false, "stale-approval")
	q.check(q.run("fail", InstallOptions{ApprovedBuilds: []string{"fruit"}}), true, "operation-error")
	same(t, strings.Contains(q.file(policyName), "fruit: true"), true)
	q.check(q.run("build"), true, "")
}
func TestPluginPackagesUnknownRun(t *testing.T) {
	q := packageHost(t)
	put(t, q.manager.userFile(".plugin-manager/run.json"), "[]")
	q.check(q.run("fruit"), false, "operation-error")
	same(t, strings.Contains(q.calls(), "add "), false)
	same(t, q.file(".plugin-manager/run.json"), "[]")
}
func TestPluginPackagesCancel(t *testing.T) {
	q := packageHost(t)
	done := q.begin("hang")
	wait := make(chan *Change, 1)
	go func() { v, _ := q.manager.WaitForInstall(t.Context(), "run"); wait <- v }()
	same(t, q.manager.CancelInstall(t.Context(), "run"), "cancelled")
	r := <-done
	same(t, r.Application, "cancelled")
	same(t, r.Changed, false)
	if v := <-wait; v != nil {
		same(t, *v, r)
	}
	q.expect("installing", "cancelling")
}
func TestPluginPackagesWait(t *testing.T) {
	q := packageHost(t)
	done := q.begin("slow")
	r, e := q.manager.WaitForInstall(t.Context(), "run")
	must(t, e)
	if r == nil {
		t.Fatal("missing install")
	}
	q.check(*r, true, "")
	same(t, *r, <-done)
}
func TestPluginPackagesUpgrade(t *testing.T) {
	q := packageHost(t)
	r := q.manager.UpdateBundle(t.Context(), "extra", "2.0.0", UpdateOptions{RequestID: "run"})
	q.check(r.Result, true, "")
	same(t, r.From, "1.0.0")
	same(t, r.Step, "install")
	same(t, r.Result.Version, "2.0.0")
	same(t, q.installed("extra"), "2.0.0")
	same(t, q.selected("extra"), true)
	q.expect("checking", "installing", "installing", "applying")
}
func TestPluginPackagesUpdateChecks(t *testing.T) {
	q := packageHost(t)
	for version, code := range map[string]string{"1.0.0": "invalid-spec", "0.9.0": "invalid-spec", "3.0.0": "incompatible-version"} {
		r := q.manager.UpdateBundle(t.Context(), "extra", version, UpdateOptions{})
		same(t, r.Step, "check")
		q.check(r.Result, false, code)
	}
	same(t, strings.Contains(q.calls(), "add "), false)
	same(t, strings.Contains(q.calls(), "remove "), false)
}
func TestPluginPackagesRemove(t *testing.T) {
	q := packageHost(t)
	enabled := false
	q.check(q.run("fruit", InstallOptions{Enabled: &enabled}), true, "")
	q.check(q.result(q.manager.RemoveBundle(t.Context(), "fruit")), true, "")
	same(t, q.installed("fruit"), "")
}
func TestPluginPackagesPrivate(t *testing.T) {
	q := packageHost(t)
	r := q.run("fail")
	s := q.run("source")
	q.check(s, true, "")
	same(t, s.PackageResult.Truncated, true)
	b, e := json.Marshal([]any{r, s, q.steps, q.events})
	must(t, e)
	for _, v := range []string{"simulated-input-only", "synthetic-only", q.dir} {
		if strings.Contains(string(b), v) {
			t.Fatal("unfiltered process output")
		}
	}
}
func TestPluginPackagesSameRequest(t *testing.T) {
	q := packageHost(t)
	done := q.begin("slow")
	q.check(q.run("fruit", InstallOptions{RequestID: "run"}), false, "invalid-spec")
	q.check(<-done, true, "")
}
func TestPluginPackagesConcurrent(t *testing.T) {
	q := packageHost(t)
	out := make(chan Change, 2)
	for _, name := range []string{"apple", "pear"} {
		go func() {
			r, e := q.manager.InstallBundle(t.Context(), name, InstallOptions{})
			if e != nil {
				t.Error("concurrent install rejected")
			}
			out <- r
		}()
	}
	for range 2 {
		q.check(<-out, true, "")
	}
	same(t, q.selected("apple") && q.selected("pear"), true)
}
func TestPluginPackagesIdle(t *testing.T) {
	q := packageHost(t, func(o *ProfileOptions) { o.Packages.IdleTimeout = 1200 * time.Millisecond })
	r := q.run("hang")
	q.check(r, false, "operation-error")
	same(t, r.PackageResult.TimedOut, true)
	same(t, r.Registries, []*string{nil})
}
func TestPluginPackagesActiveRun(t *testing.T) {
	q := packageHost(t)
	raw, _ := json.Marshal(Fields{"pid": os.Getpid(), "grouped": false})
	put(t, q.manager.userFile(".plugin-manager/run.json"), string(raw))
	q.check(q.run("fruit"), false, "operation-error")
	same(t, strings.Contains(q.calls(), "add "), false)
}
func TestPluginPackagesThenFail(t *testing.T) {
	q := packageHost(t)
	r := q.run("repairfail")
	q.check(r, false, "incompatible-version")
	same(t, r.Repair, "failed")
	same(t, q.installed("repairfail"), "")
}
func TestPluginPackagesRecover(t *testing.T) {
	q := packageHost(t)
	r := q.run("wrong", InstallOptions{Expected: &PackageIdentity{"wrong", "1.0.0"}})
	q.check(r, false, "unexpected-package")
	same(t, r.Repair, "restored")
}
func hotPackageHost(t *testing.T, failed bool) *packageDemo {
	return packageHost(t, func(o *ProfileOptions) {
		o.Reconcile = func(ctx context.Context, rows []Fields, ids []string) (Reload, error) {
			if failed && slices.ContainsFunc(rows, func(row Fields) bool { return text(row["id"]) == "extra-row" }) {
				failed = false
				return Reload{}, ErrUnavailable
			}
			return Reload{Live: []LiveEntry{}}, nil
		}
	})
}
func TestPluginPackagesHotUpgrade(t *testing.T) {
	q := hotPackageHost(t, false)
	r := q.manager.UpdateBundle(t.Context(), "extra", "2.0.0", UpdateOptions{RequestID: "run"})
	same(t, r.Result.Application, "applied")
	same(t, q.installed("extra"), "2.0.0")
	q.expect("checking", "removing", "installing", "installing", "applying")
}
func TestPluginPackagesRollback(t *testing.T) {
	q := hotPackageHost(t, true)
	r := q.manager.UpdateBundle(t.Context(), "extra", "2.0.0", UpdateOptions{RequestID: "run"})
	same(t, r.Result.Application, "failed")
	if r.Restore == nil {
		t.Fatal("missing recovery")
	}
	same(t, r.Restore.Application, "applied")
	same(t, q.installed("extra"), "1.0.0")
}
func TestPluginPackagesApplying(t *testing.T) {
	var m *Manager
	var verdict string
	q := packageHost(t, func(o *ProfileOptions) {
		progress := o.Packages.Progress
		o.Packages.Progress = func(p PackageProgress) {
			progress(p)
			if p.Phase == "applying" {
				verdict = m.CancelInstall(t.Context(), p.RequestID)
			}
		}
	})
	m = q.manager
	q.check(q.run("fruit", InstallOptions{RequestID: "run"}), true, "")
	same(t, verdict, "too-late")
	same(t, q.selected("fruit"), true)
}
