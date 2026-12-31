package plugin

import (
	"testing"
)

func TestDeep324Protected(t *testing.T) {
	input := []LiveEntry{{ID: "a", EntryID: "include:a", Parent: "include", ModuleName: "stock"}, {ID: "b", EntryID: "include:b", Parent: "include", ModuleName: "other"}, {EntryID: "core", ModuleName: "@deepseek-ai/dsh-hmr"}}
	rows := []Fields{{"id": "a", "name": "stock"}, {"id": "b", "name": "stock"}}
	r := AddressEntries(input, rows, "owner")
	same(t, len(r), 3)
	same(t, r[0].PatchID, "a")
	same(t, r[1].ReadOnlyReason, "unaddressable")
	same(t, r[2].ReadOnlyReason, "management-required")
	same(t, AddressEntries(input, append(rows, rows[0]), "owner")[0].ReadOnlyReason, "unaddressable")
	same(t, AddressEntries(input, rows, "include:a")[0].ReadOnlyReason, "management-required")
	same(t, input[0].PatchID, "")
}
