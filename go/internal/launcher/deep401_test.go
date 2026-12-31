package launcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep401Include(t *testing.T) {
	dir := t.TempDir()
	c, _, e := newCollection(dir, dir, dir)
	if e != nil {
		t.Fatal(e)
	}
	cfg := Row{"path": "price.yml", "initial": []any{Row{"id": "unit", "name": prefix + "sdk-app"}},
		"patches": []any{Row{"insert": []any{Row{"id": "tax", "name": prefix + "sdk-jsonrpc-server"}}}}}
	for _, parent := range []string{"/0", "/1"} {
		if e := c.visitInclude(cfg, dir, parent, 0); e != nil {
			t.Fatal("不同分支允许引用同一个文件")
		}
	}
	if len(c.entries) != 4 || c.entries[3]["path"] != "/1/include/1" || len(c.ancestors) != 0 || len(c.ids) != 0 {
		t.Fatal("子项可见，但局部 ID 与遍历栈不能泄漏到根")
	}
	path := filepath.Join(dir, "price.yml")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("initial 不应写到用户目录")
	}
	if err := os.WriteFile(path, []byte("- name: cordis:include\n  config: {path: price.yml}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := c.visitInclude(cfg, dir, "/2", 0); e != nil {
		t.Fatal("顶层文件本身能读取")
	}
	if c.complete || len(c.notes) == 0 || c.notes[0].Path != "/2/include/0" || len(c.ancestors) != 0 {
		t.Error("真实文件优先，循环只标记当前分支并释放祖先栈")
	}
	if e := c.visitInclude(Row{"path": "../outside.yml", "initial": []any{}}, dir, "/3", 0); e == nil {
		t.Error("initial 不能放宽目录约束")
	}
}
