package profile

import (
	"testing"
)

func TestDeep260Inherited(t *testing.T) {
	o := setup(t)
	o.Layers = [][]Row{{{"id": "shelf", "config": Row{"label": "from bundle"}}}}
	e := start(t, o)
	require(t, e.Insert(t.Context(), probe("tea", Row{"label": "new"})))
	for _, id := range []string{"shelf", "tea"} {
		require(t, e.Edit(t.Context(), id, set(Row{"label": "edited"})))
	}
	for id, want := range map[string]string{"shelf": "from bundle", "tea": "new"} {
		row := entry(e, id)
		if row.Inherited["label"] != want || row.Override["label"] != "edited" || row.Inserted != (id == "tea") {
			t.Fatal("继承值、覆盖和所有权各有来源")
		}
	}
}
