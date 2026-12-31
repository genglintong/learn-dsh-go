package workflow

import (
	"strings"
	"testing"
)

func TestDeep166Output(t *testing.T) {
	r := Result{Reason: "completed", Count: 1, Rendered: "42"}
	got := r.Output("order", 20)
	if got.Code != "" || got.Text != "workflow \"order\" completed (1 agent).\nReturn value:\n42" {
		t.Fatal(got)
	}
	r.Reason = "error"
	r.Code = "AGENT_CAP"
	r.Error = "too many"
	got = r.Output("order", 20)
	if got.Code != "AGENT_CAP" || strings.Contains(got.Text, "42") || got.ErrorName != "WorkflowError" {
		t.Fatal(got)
	}
	r.Reason = "cancelled"
	got = r.Output("order", 20)
	if got.ErrorName != "AbortError" || strings.Contains(got.Text, "42") {
		t.Fatal(got)
	}
}
