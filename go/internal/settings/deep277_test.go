package settings

import (
	"testing"
)

func TestDeep277Project(t *testing.T) {
	f := load(t)
	form := Form(f.Schema)
	eq(t, Project(form, f.Config), Fields{"page": Fields{"accent": "blue"}, "tags": Fields{"a": "a"}})
	expr := Fields{"__jsExpr": "sample"}
	eq(t, Project(form, Fields{"page": expr}), Fields{"page": expr})
	eq(t, Project(form, Fields{}), Fields{})
}
