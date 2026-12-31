package learn

import "testing"

func Test391ChooseDump(t *testing.T) {
	for _, tc := range []struct {
		modes         []string
		patches, args int
		name          string
		ok            bool
	}{
		{nil, 2, 1, "", true}, {[]string{"schema", "schema"}, 2, 0, "schema", true},
		{[]string{"effective", "schema"}, 0, 0, "", false}, {[]string{"default"}, 1, 0, "", false},
		{[]string{"effective"}, 0, 1, "", false}, {[]string{"default"}, 0, 0, "default", true},
	} {
		name, ok := ChooseDump(tc.modes, tc.patches, tc.args)
		if ok != tc.ok || name != tc.name {
			t.Errorf("模式 %v，补丁 %d，应用词 %d，得到 %q %t", tc.modes, tc.patches, tc.args, name, ok)
		}
	}
}
