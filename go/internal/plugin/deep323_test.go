package plugin

import (
	"testing"
)

func TestDeep323RowIDs(t *testing.T) {
	patches := []Fields{
		{"id": "old", "disabled": true},
		{"insert": []any{Fields{"id": "shelf", "name": "cordis:group", "group": true, "config": []any{Fields{"id": "price", "name": "stock"}}}}},
		{"id": "price", "disabled": false}, {"id": "old", "disabled": false},
	}
	items, overrides := DeclaredRows(patches, []LiveEntry{{ID: "price", EntryID: "include:price"}})
	same(t, items, []BundleRow{{"price", "stock", "include:price"}})
	same(t, overrides, []string{"old"})
}
