package preset

import (
	"testing"
)

func TestDeep302Redact(t *testing.T) {
	leaf := Fields{"id": "box", "name": "stock", "disabled": Fields{"__jsExpr": "hidden"}, "config": Fields{"memo": "note"}}
	group := Fields{"group": true, "name": "set", "config": []any{leaf}}
	view := filteredRows([]any{group})
	same(t, view, []any{Fields{"group": true, "name": "set", "config": []any{Fields{"id": "box", "name": "stock", "disabled": "conditional"}}}})
	same(t, leaf["config"], Fields{"memo": "note"})
}
