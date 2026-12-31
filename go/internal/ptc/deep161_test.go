package ptc

import (
	"dsh-lesson/harness"
	"strings"
	"testing"
)

func TestDeep161Blocks(t *testing.T) {
	var idle ledger
	if idle.result("", "").Text != "(run_code completed with no output)" {
		t.Fatal("empty output")
	}
	l := ledger{left: 2000}
	l.add(chunk{Text: "before"}, nil)
	l.add(chunk{Image: "item"}, map[string]*harness.ImageRef{"item": {ID: "item"}})
	l.add(chunk{Text: "after"}, nil)
	l.truncated = true
	out := l.result("", "")
	if len(out.Blocks) != 4 || out.Blocks[1].Type != "image" || *out.Blocks[2].Text != "after" || *out.Blocks[3].Text != limited {
		t.Fatal("order")
	}
	lost := ledger{left: 80}
	lost.add(chunk{Text: "first"}, nil)
	problem := lost.result("exception", "late")
	if problem.ErrorName != "CodeRunFailedError" || !strings.Contains(problem.Text, "first") {
		t.Fatal(problem)
	}
}
