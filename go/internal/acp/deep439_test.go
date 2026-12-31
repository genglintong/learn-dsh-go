package acp

import (
	"path/filepath"
	"testing"
)

func TestDeep439Servers(t *testing.T) {
	root := t.TempDir()
	local := Fields{"name": "stock", "command": filepath.Join(root, "shop"), "args": []any{"price"}, "env": []any{Fields{"name": "LABEL", "value": "sample"}}}
	remote := Fields{"name": "prices", "type": "http", "url": "https://example.invalid/mcp", "headers": []any{Fields{"name": "X-Store", "value": "counter"}}}
	good, err := Servers([]any{local, remote}, root)
	if err != nil || len(good) != 2 || good[0].Dir != root || good[0].Env["LABEL"] != "sample" || !good[0].Fail || good[1].Transport != "streamable-http" || good[1].Headers["X-Store"] != "counter" {
		t.Fatalf("传输计划不完整 %v", err)
	}
	remote["headers"] = []any{Fields{"name": "X-Store", "value": "first"}, Fields{"name": "x-store", "value": "second"}}
	for _, bad := range []Fields{local, remote, {"name": "a", "command": "node", "args": []any{}, "env": []any{}}, {"name": "b", "type": "sse"}} {
		if items, e := Servers([]any{local, bad}, root); e == nil || items != nil {
			t.Error("未拒绝错误清单")
		}
	}
}
