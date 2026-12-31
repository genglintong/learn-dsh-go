package profile

import (
	"strings"
	"testing"
)

func TestDeep263Ownership(t *testing.T) {
	e := start(t, setup(t))
	for _, id := range []string{"a", "b"} {
		require(t, e.Insert(t.Context(), probe(id, Row{})))
	}
	require(t, e.Edit(t.Context(), "a", set(Row{"tag": "tagged"})))
	before := readDoc(t, e)
	if e.Remove(t.Context(), "shelf") != ErrInherited || readDoc(t, e) != before {
		t.Fatal("修改权不代表删除权")
	}
	require(t, e.Remove(t.Context(), "a"))
	if _, ok := e.Lookup("a"); ok || strings.Contains(readDoc(t, e), "tagged") {
		t.Fatal("还有残留")
	}
	if _, ok := e.Lookup("b"); !ok {
		t.Fatal("误删其他插件")
	}
	require(t, e.Remove(t.Context(), "b"))
	checkTemplate(t, e)
}
