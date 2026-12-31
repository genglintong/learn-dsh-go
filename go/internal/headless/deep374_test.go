package headless

import (
	"slices"
	"testing"
)

func TestDeep374Options(t *testing.T) {
	dir := t.TempDir()
	o, err := Parse([]string{"--patch", "a", "--patch=b", "--permission-mode", " read-only ", "--approval-policy=never", "--add-dir", dir, "--add-dir=" + dir, "--json", "查", "--", "--库存"}, true)
	if err != nil || !o.JSON || o.Pipe || o.Task != "查 --库存" || o.Permission != "read-only" || o.Approval != "never" || !slices.Equal(o.Roots, []string{dir}) || !slices.Equal(o.Patches, []string{"a", "b"}) {
		t.Fatal("检查参数来源与顺序")
	}
	for _, args := range [][]string{nil, {"-", "x"}, {" "}, {"--approval-policy", "yes"}, {"--permission-mode="}, {"--add-dir", "../x"}, {"--session-id"}, {"--json", "--patch", "x"}} {
		if _, err := Parse(args, true); err == nil {
			t.Error("未拒绝", args)
		}
	}
	o, err = Parse(nil, false)
	if err != nil || !o.Pipe {
		t.Error("非交互时等管道")
	}
}
