package learn

import (
	"reflect"
	"testing"
)

func Test382Argument(t *testing.T) {
	for raw, want := range map[string]any{"": map[string]any{}, "{\"n\":3}": map[string]any{"n": 3.0}, "[1e400]": "[1e400]", "{": "{", "null": nil, "42": 42.0} {
		if got := ToolArgument(raw); !reflect.DeepEqual(got, want) {
			t.Error(raw, got)
		}
	}
}
