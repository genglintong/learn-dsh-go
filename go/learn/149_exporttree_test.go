package learn

import (
	"slices"
	"testing"
)

func Test149Tree(t *testing.T) {
	child := ExportNode{ID: "grand", Origin: "subagent"}
	root := ExportNode{ID: "root", Children: []ExportNode{
		{"side", "side", []ExportNode{{"other", "subagent", nil}}},
		{"first", "subagent", []ExportNode{child}}, {"second", "subagent", nil}, child, {"root", "subagent", nil}}}
	if got := ExportChildren(root, true); !slices.Equal(got, []string{"root", "first", "grand", "second"}) {
		t.Fatal(got)
	}
	if got := ExportChildren(root, false); !slices.Equal(got, []string{"root"}) {
		t.Fatal(got)
	}
}
