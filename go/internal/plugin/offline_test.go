package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPluginRealPackage(t *testing.T) {
	input := os.Getenv("DSH_TEST_PACKAGE_ARCHIVE")
	if input == "" {
		t.Skip("run the offline pnpm contract with an explicit test runner")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "stock.tgz")
	data, e := os.ReadFile(input)
	must(t, e)
	must(t, os.WriteFile(file, data, 0600))
	put(t, filepath.Join(dir, "package.json"), `{"name":"dsh-profile-test","private":true,"dsh":{"profile":{"bundles":[]}}}`)
	cfg := &PackageOptions{Command: os.Getenv("DSH_TEST_PNPM_NODE"), Args: []string{os.Getenv("DSH_TEST_PNPM_SCRIPT"), "--config.offline=true", "--config.ignore-scripts=true", "--config.ignore-pnpmfile=true"}, Fallbacks: []string{}}
	m, e := OpenManager(ProfileOptions{Dir: dir, Packages: cfg})
	must(t, e)
	defer m.Close()
	i, e := m.Inspect(t.Context(), file)
	must(t, e)
	same(t, i["kind"], "tarball")
	disabled := false
	r, e := m.InstallBundle(t.Context(), file, InstallOptions{Enabled: &disabled})
	must(t, e)
	same(t, r.Error, (*Fault)(nil))
	same(t, r.Application, "restart-required")
	same(t, r.Version, "1.0.0")
	same(t, r.Changed, true)
	same(t, r.Bundle, "stock")
	v, e := m.listing("stock")
	must(t, e)
	same(t, len(v), 1)
	same(t, v[0].Installed, true)
	same(t, v[0].Enabled, false)
	same(t, len(v[0].Rows), 1)
	same(t, v[0].Rows[0].RowID, "inventory")
	r, e = m.RemoveBundle(t.Context(), "stock")
	must(t, e)
	same(t, r.Application, "restart-required")
	after, e := m.manifest()
	must(t, e)
	same(t, len(after.dependencies), 0)
}
