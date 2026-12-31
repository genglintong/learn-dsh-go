package settings

import (
	"os"
	"testing"
)

func TestDeep286Version(t *testing.T) {
	f := load(t)
	var events []int
	f.OnUpdated(func(name string, number int) {
		if name == ns {
			events = append(events, number)
		}
	})
	eq(t, f.pick().NS, ns)
	eq(t, f.pick().Revision, 0)
	check(t, f.Update(t.Context(), ns, Fields{"wrap": "paper"}, rev(0)))
	eq(t, f.pick().Value, f.Base)
	eq(t, f.pick().Revision, 1)
	check(t, os.WriteFile(f.ed.Path(), []byte(encoded([]Fields{{"id": ns, "disabled": true}})), 0600))
	check(t, f.Reload(t.Context()))
	f.pick()
	f.pick()
	eq(t, events, []int{0, 1, 2})
}
