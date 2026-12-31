package learn

import (
	"path/filepath"
	"testing"
)

func Test439DeskMounts(t *testing.T) {
	root := t.TempDir()
	stock := DeskEndpoint{"stock", "stdio", filepath.Join(root, "lookup"), "wrong"}
	remote := DeskEndpoint{"prices", "http", "https://example.invalid/mcp", "wrong"}
	good, ok := DeskMounts(root, []DeskEndpoint{stock, remote})
	if !ok || len(good) != 2 || good[0].Dir != root || good[1].Dir != "" || good[1].Kind != "streamable-http" {
		t.Fatalf("挂载计划 %v", good)
	}
	for _, bad := range []DeskEndpoint{stock, {"a", "stdio", "node", ""}, {"b", "http", "file:///a", ""}, {"b", "sse", remote.Target, ""}} {
		if items, ok := DeskMounts(root, []DeskEndpoint{stock, bad}); ok || items != nil {
			t.Fatal("不应挂载一半")
		}
	}
}
