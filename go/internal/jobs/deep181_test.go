package jobs

import (
	"testing"
)

func TestDeep181Filter(t *testing.T) {
	owner := Owner{ID: "A", Scopes: []string{"work", "read"}}
	for _, f := range []Filter{{All: true}, {Owner: "A"}, {Scope: "work"}, {Scope: "read"}} {
		if !f.matches(owner) {
			t.Fatal(f)
		}
	}
	for _, f := range []Filter{{}, {Owner: "B"}, {Scope: "other"}} {
		if f.matches(owner) {
			t.Fatal(f)
		}
	}
	if !(Filter{Owner: "B"}).matches(Owner{}) {
		t.Fatal("unowned")
	}
}
