package launcher

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDeep419WholeLayer(t *testing.T) {
	t.Setenv("DSH_LESSON_INSTALL_ANCHOR", "")
	root := t.TempDir()
	dir := filepath.Join(root, "node_modules", "stock")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	put := func(name, data string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	put("package.json", `{"name":"stock","version":"1.0.0","dsh":{"bundle":{"patch":["first.yml","last.yml"]}}}`)
	put("first.yml", "- id: tool-fs\n  config: {write: false}\n")
	put("last.yml", "[")
	s := Selection{Dir: root, Bundles: []string{prefix + "sdk-minimal", "stock"}}
	layers, skipped, e := s.Layers(root, Request{Mode: Defaults})
	if e != nil || len(layers) != 1 || layers[0].Label != prefix+"sdk-minimal" || !slices.Equal(skipped, []string{"stock"}) {
		t.Fatal("第二份文件损坏，不能交出第一份的部分修改")
	}
	put("last.yml", "- id: tool-fs\n  config: {read: true, readImage: false, write: false, edit: false}\n")
	start, skipped, _, e := s.startup(root)
	if e != nil || len(skipped) != 0 || len(start.Changes) != 1 {
		t.Fatal("修复后下一次启动应重新接纳整包")
	}
	put("last.yml", "- id: tool-fs\n  config: {write: true}\n")
	loaded := start.Changes[0]["config"].(Row)
	if loaded["read"] != true || loaded["write"] != false {
		t.Fatal("已接纳的启动值不能再从原路径读一遍")
	}
	reloaded, _, _, e := s.startup(root)
	if e != nil || len(reloaded.Changes) != 1 || reloaded.Changes[0]["config"].(Row)["write"] != true {
		t.Fatal("下一次启动才能读到新值")
	}
}
