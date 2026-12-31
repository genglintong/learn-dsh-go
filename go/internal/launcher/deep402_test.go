package launcher

import "testing"

func TestDeep402Register(t *testing.T) {
	dir := t.TempDir()
	c, _, e := newCollection(dir, dir, dir)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct{ plugin, key, status, tree string }{
		{"cordis:group", "entryList", "absent", "group"},
		{"cordis:include", "includeConfig", "absent", "include"},
		{prefix + "agent", "unknownConfig", "absent", ""},
		{prefix + "sdk-app", "config0", "schema", ""},
		{prefix + "sdk-app", "config0", "schema", ""},
		{prefix + "agent-preset", "config1", "schema", ""},
		{prefix + "tool-document", "config2", "partial", ""},
		{"shop-plugin", "unknownConfig", "error", ""},
	} {
		k, status, tree := c.register(tc.plugin, "/0")
		if k != tc.key || status != tc.status || tree != tc.tree {
			t.Errorf("%s 需要引用 %s、状态 %s 和载体 %s", tc.plugin, tc.key, tc.status, tc.tree)
		}
	}
	if c.projected != 3 || len(c.notes) < 2 || c.complete {
		t.Error("重复声明复用定义，投影受限和未知插件都有诊断")
	}
}
