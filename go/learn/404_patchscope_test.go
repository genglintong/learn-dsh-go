package learn

import "testing"

func Test404PatchReference(t *testing.T) {
	items := []PatchBinding{{"price", "old", "config0"}, {"price", "quote", "config1"}, {"tax", "fee", "config2"}}
	for _, tc := range []struct {
		id, name string
		insert   bool
		want     string
	}{
		{"price", "", false, "config1"}, {"price", "quote", false, "config1"},
		{"price", "old", false, ""}, {"price", "quote", true, ""}, {"missing", "", false, ""},
	} {
		if got := PatchReference(items, tc.id, tc.name, tc.insert); got != tc.want {
			t.Errorf("补丁 %+v 错用了 %q", tc, got)
		}
	}
	if PatchReference(append(items, PatchBinding{ID: "price"}), "price", "", false) != "" {
		t.Error("末项无效也不能复活旧目标")
	}
}
