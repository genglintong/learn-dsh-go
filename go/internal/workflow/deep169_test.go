package workflow

import (
	"testing"
)

func TestDeep169Admission(t *testing.T) {
	quota := admissions{limit: 1}
	bad := Request{Seq: 1, Prompt: "price", Schema: Schema{"type": "object", "minimum": 1}}
	if _, e := quota.reserve(bad); e == nil || e.Seq != 1 || e.Code != "UNSUPPORTED_SCHEMA" || quota.started != 0 {
		t.Fatal(e, quota)
	}
	r, e := quota.reserve(Request{Seq: 2, Prompt: "unit"})
	if e != nil || r.ticket != 2 || r.Seq != 1 || quota.started != 1 {
		t.Fatal(r, e, quota)
	}
	if _, e := quota.reserve(Request{Seq: 3, Prompt: "qty"}); e == nil || e.Code != "AGENT_CAP" {
		t.Fatal(e)
	}
	if _, e := quota.reserve(Request{Seq: 3, Prompt: "dup"}); e == nil || e.Code != "INVALID_ARGUMENT" {
		t.Fatal(e)
	}
}
