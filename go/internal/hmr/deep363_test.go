package hmr

import (
	"testing"
)

func TestDeep363AffectedOwner(t *testing.T) {
	entries := map[string]Fiber{
		"line": {ID: "line", Parent: "stock"}, "stock": {ID: "stock", Parent: "group", Managed: true},
		"group": {ID: "group", Parent: "stock", Managed: true},
	}
	changed := Set{"line": true}
	same(t, HasOwner("line", entries, changed), false)
	changed["group"] = true
	same(t, HasOwner("line", entries, changed), true)
	same(t, HasOwner("gone", entries, changed), false)
}
