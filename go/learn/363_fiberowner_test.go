package learn

import (
	"testing"
)

func Test363Owner(t *testing.T) {
	parent := map[string]string{"item": "stock", "stock": "group", "group": "stock"}
	changes := map[string]bool{"item": true, "group": true}
	managed := map[string]bool{"stock": true, "group": true}
	if got := ManagedAncestor("item", parent, managed, changes); got != "group" {
		t.Error(got)
	}
	delete(changes, "group")
	if got := ManagedAncestor("item", parent, managed, changes); got != "" {
		t.Error(got)
	}
	managed["item"] = true
	if got := ManagedAncestor("item", parent, managed, changes); got != "item" {
		t.Error(got)
	}
}
