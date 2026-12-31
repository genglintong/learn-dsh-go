package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeep397Anchor(t *testing.T) {
	dir := t.TempDir()
	item := Row{"name": "./quotes/price #1.js"}
	literal := Row{"name": "./not-a-plugin"}
	plain := Row{"name": "pkg", "config": []any{literal}}
	group := Row{"name": "cordis:group", "group": true, "config": []any{item, plain}}
	anchor(group, dir)
	name, _ := item["name"].(string)
	if !strings.HasPrefix(name, "file:///") || !strings.HasSuffix(name, "/quotes/price%20%231.js") {
		t.Fatal("相对插件名要以补丁文件所在目录为锚，井号属于文件名")
	}
	if plain["name"] != "pkg" || literal["name"] != "./not-a-plugin" {
		t.Fatal("包名和普通配置对象不能被改写")
	}
	path := filepath.Join(dir, "custom.yml")
	if err := os.WriteFile(path, []byte("- id: price\n  name: ./assert.js\n- insert: [{name: ./plugin.js}]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	l, e := fileLayer(path)
	if e != nil || l.Patches[0]["name"] != "./assert.js" {
		t.Error("用于比对身份的名字保持字面值")
	}
}
