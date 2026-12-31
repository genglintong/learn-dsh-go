package ptc

import (
	"testing"
)

func TestDeep153Shape(t *testing.T) {
	fields := map[string]any{"n": map[string]any{"type": "integer"}, "a-b": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}
	input := map[string]any{"type": "object", "properties": fields, "required": []any{"n"}}
	if got := shape(input, 0); got != "{ \"a-b\"?: Array<string>; n: number }" {
		t.Fatal(got)
	}
	if shape(input, 9) != "JsonValue" || shape(map[string]any{"enum": []any{"a", "b"}}, 0) != "\"a\" | \"b\"" {
		t.Fatal("bounds")
	}
}
