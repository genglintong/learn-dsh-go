package preset

import (
	"testing"
)

func TestDeep296Progress(t *testing.T) {
	closed := 0
	r := New(Defaults{}, map[string]Module{
		"store": {Start: func(Fields, Fields) (Contribution, error) {
			return Contribution{Services: Fields{"stock": 3}, Close: func() { closed++ }}, nil
		}},
		"read": {Requires: []string{"stock"}, Start: func(_ Fields, s Fields) (Contribution, error) {
			same(t, s["stock"], 3)
			return Contribution{Tools: []string{"read"}}, nil
		}},
		"wait": {Requires: []string{"price"}},
	})
	defer r.Close()
	d := Definition{ID: "ok", Plugins: []any{Fields{"name": "read"}, Fields{"name": "store", "isolate": Fields{"stock": true}}}}
	add(t, r, d)
	b := mount(t, r, "ok")
	assertTools(t, b, "read")
	d.ID = "stuck"
	d.Plugins = append(d.Plugins, Fields{"name": "wait"})
	add(t, r, d)
	_, e := r.Acquire(d.ID)
	same(t, e, ErrInvalid)
	same(t, closed, 1)
	b.Close()
	r.Close()
	same(t, closed, 2)
}
