package settings

import (
	"testing"
)

func TestDeep280Merge(t *testing.T) {
	old := Fields{"a": Fields{"label": "纸盒", "count": 4}, "list": []any{1, 2}}
	out := Merge(old, Fields{"a": Fields{"count": 6}, "list": []any{0}})
	eq(t, out, Fields{"a": Fields{"label": "纸盒", "count": 6}, "list": []any{0}})
	eq(t, old["a"].(Fields)["count"], 4)
}
