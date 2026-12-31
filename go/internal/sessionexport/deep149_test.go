package sessionexport

import (
	"slices"
	"testing"
)

func TestDeep149Walk(t *testing.T) {
	node := func(id, origin string, kids ...Object) Object {
		return Object{"session": Object{"header": Object{"id": id, "origin": origin}}, "descendants": kids}
	}
	child := node("g", "subagent")
	group := []Object{node("a", "subagent", child), node("side", "side", node("omit", "subagent")), node("b", "subagent"), child, node("root", "subagent")}
	var ids []string
	err := walkSubagents(group, "root", func(id string) error { ids = append(ids, id); return nil })
	if err != nil || !slices.Equal(ids, []string{"a", "g", "b"}) {
		t.Fatal(ids, err)
	}
	if walkSubagents(group, "root", func(string) error { return invalid }) != invalid {
		t.Fatal("lost error")
	}
}
