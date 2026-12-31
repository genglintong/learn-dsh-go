package discovery

import (
	"testing"
)

func TestDeep234Requirement(t *testing.T) {
	for _, tc := range []struct {
		required Requirement
		known    bool
		want     string
	}{
		{Requirement{}, false, Unsupported}, {Requirement{}, true, ""}, {Requirement{Invalid: true}, true, Unsupported},
		{Requirement{Minimum: "0.2"}, true, Unsupported}, {Requirement{Minimum: "0.2.3-alpha.10"}, false, Upgrade},
		{Requirement{Minimum: "0.2.3"}, true, Upgrade}, {Requirement{Minimum: "0.2.3-alpha.2"}, false, ""},
	} {
		if gateOf(tc.required, tc.known, "0.2.3-alpha.3") != tc.want {
			t.Fatal("版本判定没有覆盖内建和动态模型")
		}
	}
}
