package harness

import (
	"testing"
)

func TestDeep247Rejection(t *testing.T) {
	for _, tc := range []struct {
		fault  string
		status int
		want   string
		reject bool
	}{
		{"QUOTA", 402, "ACCOUNT_QUOTA", false}, {"QUOTA", 0, "ACCOUNT_QUOTA", false}, {"AUTH", 401, "ACCOUNT_TOKEN_INVALID", true},
		{"PERMISSION", 403, "PERMISSION", false}, {"TRANSPORT", 0, "TRANSPORT", false},
	} {
		if code, remove := accountError(tc.fault, tc.status); code != tc.want || remove != tc.reject {
			t.Fatal("区分授权已失效、额度和权限")
		}
	}
}
