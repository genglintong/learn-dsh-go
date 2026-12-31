package learn

import (
	"slices"
	"testing"
)

func Test303Capabilities(t *testing.T) {
	host := []string{"read", "write", "todo"}
	tools := NarrowPresetTools(host, []string{"todo", "bash", "read", "read"})
	if !slices.Equal(tools, []string{"read", "todo"}) {
		t.Fatal("按宿主顺序取交集")
	}
	if len(NarrowPresetTools(host, nil)) != 0 {
		t.Fatal("空预设没有工具")
	}
	tools[0] = "change"
	if host[0] != "read" {
		t.Fatal("共享工具表不可写穿")
	}
}
