package plugin

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDeep416ActivateAll(t *testing.T) {
	dir, e := filepath.EvalSymlinks(t.TempDir())
	must(t, e)
	m := Manager{opts: ProfileOptions{Dir: dir, Host: HostPlatform{Name: "linux"}}}
	manifest := m.userFile("package.json")
	const state = `{"theme":"sand","dependencies":{"stock":"1","alarm":"2","paper":"3"},"dsh":{"profile":{"bundles":["base"],"extra":true}}}`
	put(t, manifest, state)
	for _, name := range []string{"stock", "alarm", "paper"} {
		path := m.userFile(filepath.Join("node_modules", name))
		meta := `{"name":"` + name + `","dsh":{"bundle":{"patch":"rows.yml","platforms":["linux"]}}}`
		if name == "alarm" {
			meta = `{"name":"alarm","dsh":{"bundle":{"patch":"rows.yml","platforms":["aix"]}}}`
		}
		if name == "paper" {
			meta = `{"name":"paper"}`
		}
		put(t, filepath.Join(path, "package.json"), meta)
		put(t, filepath.Join(path, "rows.yml"), "[]\n")
	}
	before := manifestView{}
	after, e := m.manifest()
	must(t, e)
	var diag bytes.Buffer
	if e = m.activateCLI(before, after, &diag); !errors.Is(e, ErrPlatform) {
		t.Fatal("alarm 平台不符，要拒绝整批启用")
	}
	raw, e := os.ReadFile(manifest)
	if e != nil || string(raw) != state {
		t.Fatal("不能先把 stock 写进去")
	}
	put(t, m.userFile(filepath.Join("node_modules", "alarm", "package.json")), `{"name":"alarm","dsh":{"bundle":{"patch":"rows.yml"}}}`)
	must(t, m.activateCLI(before, after, &diag))
	got, e := m.manifest()
	must(t, e)
	if !slices.Equal(got.selected, []string{"base", "stock", "alarm"}) || got.data["theme"] != "sand" || object(object(got.data["dsh"])["profile"])["extra"] != true || !slices.Equal(after.dependencies, got.dependencies) || !bytes.Contains(diag.Bytes(), []byte("plain dependency")) {
		t.Error("写成功后复读顺序、无关字段和普通包提示")
	}
}
