package workflow

import (
	"strings"
	"testing"
)

func TestDeep172Branches(t *testing.T) {
	item := Schema{"oneOf": []any{Schema{"type": "integer"}, Schema{"type": "number"}}}
	s := Schema{"type": "object", "properties": Schema{"price": item}, "required": []any{"price"}, "additionalProperties": false}
	if !Supported(s) {
		t.Fatal("schema")
	}
	if err := Check(s, Schema{"price": 7.5}, ""); err != "" {
		t.Fatal(err)
	}
	for _, bad := range []Schema{{"price": 7.0}, {"price": false}, {"price": 7.5, "cost": 8.0}, {}} {
		if problem := Check(s, bad, "order"); !strings.Contains(problem, "order.") {
			t.Fatal(problem, bad)
		}
	}
}
