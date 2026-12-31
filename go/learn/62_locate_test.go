package learn

import "testing"

func Test62RepairAction(t *testing.T) {
	const p = "lib/price.go"
	hit := FileReceipt{"grep", p, "v2", true}
	old := FileReceipt{"read", p, "v1", true}
	fresh := FileReceipt{"read", p, "v2", true}
	for _, tc := range []struct {
		events []FileReceipt
		want   string
	}{
		{[]FileReceipt{{"glob", p, "", true}}, "grep"},
		{[]FileReceipt{hit, {"read", "other.go", "v2", true}}, "read"},
		{[]FileReceipt{hit, {"read", p, "v2", false}}, "read"},
		{[]FileReceipt{old, hit}, "reread"},
		{[]FileReceipt{hit, old, fresh}, "edit"},
		{[]FileReceipt{fresh}, "edit"},
	} {
		got := RepairAction(p, "v2", tc.events)
		t.Logf("%v → %s", tc.events, got)
		if got != tc.want {
			t.Errorf("want %s", tc.want)
		}
	}
}
