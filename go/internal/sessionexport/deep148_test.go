package sessionexport

import (
	"reflect"
	"testing"
)

func TestDeep148Fields(t *testing.T) {
	raw := Object{"id": "alpha", "version": 4, "createdAt": 4, "isSeeded": false, "path": "hidden", "live": true, "origin": "subagent", "parentSession": "root"}
	h := Header(raw)
	if !reflect.DeepEqual(h, Object{"type": "session", "id": "alpha", "version": 4, "createdAt": 4, "isSeeded": false, "delegationDepth": 0, "origin": "subagent", "parentSession": "root"}) {
		t.Fatal(h)
	}
	h["id"] = "other"
	if raw["id"] != "alpha" || raw["type"] != nil {
		t.Fatal(raw)
	}
}
