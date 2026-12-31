package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep414HostLookup(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	must(t, e)
	store := filepath.Join(root, "host", "node_modules", ".pnpm")
	host := filepath.Join(store, "app@1", "node_modules", "app", "package.json")
	profile := filepath.Join(root, "shop")
	put(t, host, `{"name":"app"}`)
	put(t, filepath.Join(profile, "node_modules", "stock", "package.json"), `{"name":"stock","dsh":{"bundle":{"patch":"local.yml"}}}`)
	ordinary := filepath.Join(store, "node_modules", "stock", "package.json")
	put(t, ordinary, `{"name":"stock"}`)
	m := Manager{opts: ProfileOptions{Dir: profile, Anchor: host}}
	if _, e = m.resolve("stock"); !errors.Is(e, failure("not-bundle")) {
		t.Fatal("安装层已经命中了普通包，不可回落到同名本地插件")
	}
	t.Logf("安装层先找到普通包 → stock 返回 %v，未采用店铺配置", e)
	near := filepath.Join(store, "app@1", "node_modules", "stock", "package.json")
	put(t, near, `{"name":"stock","dsh":{"bundle":{"patch":"host.yml"}}}`)
	layer, e := m.resolve("stock")
	if e != nil || layer.definition["patch"] != "host.yml" {
		t.Fatal("先查应用周围的直接依赖")
	}
	t.Logf("再加直接依赖 → stock 使用 %v", layer.definition["patch"])
	must(t, os.Remove(near))
	must(t, os.Remove(ordinary))
	put(t, filepath.Join(root, "node_modules", "stock", "package.json"), `{"name":"stock"}`)
	// An empty package directory has no manifest. It cannot shadow a bundle.
	layer, e = m.resolve("stock")
	if e != nil || layer.definition["patch"] != "local.yml" {
		t.Fatal("无清单的空目录和安装树外的父目录都不能遮住本地插件")
	}
	t.Logf("上层只剩空目录 → stock 使用 %v", layer.definition["patch"])
	if _, e := installationRoots("relative/package.json"); e == nil {
		t.Error("拒绝相对安装入口")
	}
}
