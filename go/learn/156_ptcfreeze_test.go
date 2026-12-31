package learn

import (
	"testing"
)

func Test156Freeze(t *testing.T) {
	inner := map[string]any{"path": "unit.txt"}
	snap, ok := FreezeArgs(map[string]any{"read": inner})
	inner["path"] = "later"
	if !ok || snap["read"].(map[string]any)["path"] != "unit.txt" {
		t.Fatal(snap)
	}
	if _, ok := FreezeArgs(map[string]any{"x": func() {}}); ok {
		t.Fatal("not JSON")
	}
	if _, ok := FreezeArgs(nil); ok {
		t.Fatal("missing")
	}
}
