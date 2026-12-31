package workflow

import (
	"strings"
	"testing"
)

func TestDeep165Meta(t *testing.T) {
	phase := Schema{"title": "price", "model": "cost"}
	meta := Schema{"name": "order", "description": "sum", "phases": []any{phase}}
	if name, msg := metadata(meta); name != "order" || msg != "" {
		t.Fatal(name, msg)
	}
	phase["title"] = ""
	meta["stage"] = "old"
	phase["kind"] = "old"
	_, msg := metadata(meta)
	for _, key := range []string{"meta.stage", "meta.phases[0].kind", "meta.phases[0].title"} {
		if !strings.Contains(msg, key) {
			t.Fatal(msg)
		}
	}
}
