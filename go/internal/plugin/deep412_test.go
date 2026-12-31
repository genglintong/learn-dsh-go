package plugin

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestDeep412Precheck(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	must(t, e)
	dir := filepath.Join(root, "shop")
	pkg := filepath.Join(root, "inventory")
	put(t, filepath.Join(pkg, "package.json"), "{\"name\":\"stock\",\"version\":\"1.0.0\",\"engines\":{\"dsh\":\">=14\"}}")
	m := Manager{opts: ProfileOptions{Dir: dir, Packages: &PackageOptions{LocalRoot: root}}, packages: newPackageState()}
	defer m.packages.stop()
	args := []string{"add", "--offline", "unknown", "file:" + pkg}
	if e = m.preflightCLI(t.Context(), args); !errors.Is(e, ErrIncompatible) {
		t.Fatal("离线跳过仓库查询，但本地包已知的版本冲突仍要拒绝")
	}
	must(t, SetVersionExemption(t.Context(), dir, "stock@1.0.0", RuntimeVersion, true, true))
	must(t, m.preflightCLI(t.Context(), args))
	must(t, m.preflightCLI(t.Context(), []string{"why", "file:" + pkg}))
	must(t, m.preflightCLI(t.Context(), []string{"add", "file:" + filepath.Join(root, "missing")}))
	if !errors.Is(m.preflightCLI(t.Context(), []string{"add", "--registry=invalid", "stock"}), ErrRegistry) {
		t.Error("无效源不能被静默换成默认源")
	}
}
