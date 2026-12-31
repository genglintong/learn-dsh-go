package learn

import (
	"fmt"
	"slices"
	"testing"
)

func Test91Pages(t *testing.T) {
	first := MCPPage{Next: "p2", Items: []string{"pencil"}}
	last := MCPPage{Cursor: "p2", Items: []string{"terms"}}
	got, ok := GatherPages("", []MCPPage{first, last})
	if !ok || !slices.Equal(got, []string{"pencil", "terms"}) {
		t.Fatal("only part of the catalog arrived")
	}
	repeated := MCPPage{Cursor: "p2", Next: "p2", Items: []string{"pencil"}}
	got, ok = GatherPages("", []MCPPage{first, repeated})
	if !ok || len(got) != 1 {
		t.Fatal("same page twice")
	}
	changed := MCPPage{Cursor: "p2", Next: "p2", Items: []string{"ruler"}}
	got, ok = GatherPages("", []MCPPage{first, changed, last})
	if !ok || len(got) != 3 {
		t.Fatal("a repeated cursor alone cannot drop a new page")
	}
	for _, bad := range [][]MCPPage{{first}, {last}, {first, {Cursor: "p2", Failed: true}}} {
		if got, ok := GatherPages("", bad); ok || len(got) != 0 {
			t.Fatal("partial catalog escaped")
		}
	}
	many := make([]MCPPage, 65)
	for i := range many {
		many[i] = MCPPage{Cursor: fmt.Sprint(i), Next: fmt.Sprint(i + 1)}
	}
	many[64].Next = ""
	if _, ok := GatherPages("0", many); ok {
		t.Fatal("page cap should reject 65 pages")
	}
}
