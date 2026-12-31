package plugin

import (
	"testing"
)

func TestDeep339Details(t *testing.T) {
	q := packageLesson(t, false)
	r, e := q.manager.ListVersions(t.Context(), "extra")
	must(t, e)
	same(t, r.Status, "listed")
	same(t, r.Omitted, 1)
	same(t, len(r.Versions), 2)
	same(t, r.Versions[0].Version, "3.0.0")
	same(t, r.Versions[0].Incompatible != nil, true)
	same(t, r.Versions[1].Version, "2.0.0")
	same(t, r.Versions[1].Tags, []string{"latest"})
}
