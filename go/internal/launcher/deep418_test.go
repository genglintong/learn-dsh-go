package launcher

import (
	"slices"
	"testing"
)

func TestDeep418IdentifyHost(t *testing.T) {
	for _, tc := range []struct {
		bundles []string
		want    string
	}{
		{[]string{"early", prefix + "base", "stock", prefix + "headless", "sale"}, "headless"},
		{[]string{prefix + "sdk-minimal", "stock"}, "sdk-minimal"},
		{[]string{prefix + "base", prefix + "headless", prefix + "web-app"}, ""},
		{[]string{prefix + "headless", prefix + "base"}, ""},
		{[]string{prefix + "sdk-minimal", prefix + "sdk-minimal"}, ""},
		{[]string{"stock"}, ""},
	} {
		before := slices.Clone(tc.bundles)
		name, err := (Selection{Dir: "shop", Bundles: tc.bundles}).Runtime()
		if name != tc.want || (err != nil) != (tc.want == "") || !slices.Equal(before, tc.bundles) {
			t.Fatalf("只读识别内置顺序 %v，预期应用 %q，得到 %q", before, tc.want, name)
		}
	}
}
