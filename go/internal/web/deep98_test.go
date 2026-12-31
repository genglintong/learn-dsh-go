package web

import (
	"testing"
)

func TestDeep98Selection(t *testing.T) {
	ready := []string{NativeSearch, APISearch}
	for _, tt := range []struct {
		choice, prefer string
		servers        []string
		want, code     string
	}{
		{"other", NativeSearch, ready, "", "WEB_PROVIDER_CONFIGURED_MISSING"},
		{APISearch, NativeSearch, ready, APISearch, ""},
		{"", NativeSearch, ready, NativeSearch, ""},
		{"", "", ready, "", "WEB_PROVIDER_AMBIGUOUS"},
		{"", "absent", nil, "", "WEB_PROVIDER_UNAVAILABLE"},
		{"", APISearch, []string{NativeSearch}, NativeSearch, ""},
	} {
		got, err := chooseProvider(tt.choice, tt.prefer, tt.servers)
		code := ""
		if err != nil {
			code = err.Code
		}
		if got != tt.want || code != tt.code {
			t.Errorf("候选 %v 指定 %q 偏好 %q，得到 %q %s，希望 %q %s", tt.servers, tt.choice, tt.prefer, got, code, tt.want, tt.code)
		}
	}
}
