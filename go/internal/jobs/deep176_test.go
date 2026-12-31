package jobs

import (
	"context"
	"strings"
	"testing"
)

func TestDeep176Claim(t *testing.T) {
	c := Default()
	c.Controls = true
	c.Limit = 1
	r := New(c)
	defer r.Close()
	owner := Owner{ID: "parent", Record: func(string, any) error { return nil }}
	opened := 0
	x := Task{ID: "job", Kind: "workflow", Label: "sum", Open: func() { opened++ }, Run: func(ctx context.Context, log func(string, bool)) Outcome {
		<-ctx.Done()
		return Outcome{Status: "killed"}
	}}
	id, issue := r.Start(t.Context(), owner, x)
	if id == "" || issue.Code != "" || opened != 1 {
		t.Fatal(id, issue.Code, opened)
	}
	if _, e := r.Start(t.Context(), owner, x); e.Code == "" || opened != 1 {
		t.Fatal("超过名额仍然登记")
	}
	if out := r.Kill("other", id, ""); out.Code != "JOB_FOREIGN_SESSION" {
		t.Fatal(out.Code)
	}
	if out := r.Kill("parent", id, ""); out.Code != "" {
		t.Fatal(out.Code)
	}
	if out := r.Read(t.Context(), "parent", id, 1000); !strings.Contains(out.Text, "killed") {
		t.Fatal(out.Text)
	}
}
