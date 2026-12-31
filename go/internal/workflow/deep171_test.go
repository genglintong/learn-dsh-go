package workflow

import (
	"testing"
)

func TestDeep171Shape(t *testing.T) {
	root := Schema{"type": "object", "properties": Schema{"note": Schema{"title": "any"}}, "required": []any{"note"}}
	if !Supported(root) {
		t.Fatal("有效的说明字段")
	}
	root["required"] = []any{"missing"}
	for _, bad := range []any{root, nil, Schema{"type": "number"}, Schema{"type": "object", "extra": 1}, Schema{"type": "object", "properties": Schema{"rate": Schema{"type": "integer", "minimum": 1}}}} {
		if Supported(bad) {
			t.Fatal(bad)
		}
	}
}
