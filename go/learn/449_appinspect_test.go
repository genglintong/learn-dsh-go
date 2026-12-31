package learn

import "testing"

func Test449InspectDesk(t *testing.T) {
	rows := map[string]string{"include:present": "schema"}
	for _, x := range []struct {
		p, m string
		v    any
		want string
	}{
		{"Other", "bad", 42, "INSPECT_PROVIDER_NOT_FOUND"}, {"Config", "bad", 42, "INSPECT_METHOD_NOT_FOUND"},
		{"Config", "listConfigs", 42, "INSPECT_INVALID_INPUT"}, {"Config", "listConfigs", "", "INVALID_ARGS"},
		{"Config", "listConfigs", "none", "INSPECT_TARGET_NOT_FOUND"}, {"Config", "listConfigs", "include:present", "schema"},
	} {
		if got := InspectDesk(x.p, x.m, x.v, rows); got != x.want {
			t.Fatalf("期望 %s 实际 %s", x.want, got)
		}
	}
}
