package preset

import (
	"testing"
)

func TestDeep291Disabled(t *testing.T) {
	expr := Fields{"__jsExpr": "show"}
	same(t, inheritedEnabled(false, expr), false)
	same(t, inheritedEnabled("conditional", true), false)
	same(t, inheritedEnabled("conditional", false), "conditional")
	same(t, inheritedEnabled(true, expr), "conditional")
	same(t, inheritedEnabled(true, nil), true)
}
