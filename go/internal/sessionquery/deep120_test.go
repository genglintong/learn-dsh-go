package sessionquery

import (
	"testing"
)

func TestDeep120Identity(t *testing.T) {
	h := Object{"id": "same", "createdAt": 5, "cwd": "/src", "isSeeded": false}
	live := copyObject(h)
	live["delegationDepth"] = 0
	if !compatible(live, h) {
		t.Fatal("zero depth should match a missing depth")
	}
	for k, v := range (Object{"id": "other", "createdAt": 9, "cwd": "/other", "parentSession": "x", "isSeeded": true, "delegationDepth": 1}) {
		other := copyObject(h)
		other[k] = v
		if compatible(live, other) {
			t.Error("missed conflict", k)
		}
	}
}
