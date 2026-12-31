package ptc

import (
	"slices"
	"strings"
	"testing"
)

func TestDeep154Compile(t *testing.T) {
	c := Default()
	old := []string{"x", "n"}
	p, err := compile("const n:number=await Promise.resolve(7); const {a}=x", c, old)
	if err != nil || !slices.Equal(p.inherited, []string{"x"}) || !slices.Contains(p.names, "a") || strings.Contains(p.source, ":number") {
		t.Fatal(p, err)
	}
	if _, err := compile("return 42", c, nil); err == nil {
		t.Fatal("top return")
	}
	c.Mode = "per-call"
	if q, err := compile("return 7", c, old); err != nil || len(q.names) != 0 {
		t.Fatal(q, err)
	}
}
