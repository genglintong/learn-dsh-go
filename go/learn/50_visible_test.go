package learn

import "testing"

func Test50Visibility(t *testing.T) {
	h := []RuleEvent{{"root", "old", false}, {"", "new", false}}
	for _, tc := range []struct{ profile, version, want string }{
		{"root", "new", "none"}, {"root", "newer", "replace"}, {"root", "", "remove"}, {"sub", "", "reset"},
	} {
		if got := RuleAfterResume(h, tc.profile, tc.version); got != tc.want {
			t.Fatalf("%+v 得到 %s", tc, got)
		}
	}
	h[0].Hidden = true
	if got := RuleAfterResume(h, "root", "new"); got != "baseline" {
		t.Fatalf("摘要遮住基线后得到 %s", got)
	}
	if got := RuleAfterResume(nil, "root", ""); got != "none" {
		t.Fatal(got)
	}
}
