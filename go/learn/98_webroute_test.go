package learn

import (
	"testing"
)

func Test98ChooseWeb(t *testing.T) {
	both := []string{"http", "api"}
	for _, tt := range []struct {
		selected, preferred string
		ready               []string
		want                string
	}{
		{"http", "api", both, "http"}, {"old", "api", both, "!missing"},
		{"", "api", both, "api"}, {"", "", both, "!ambiguous"},
		{"", "api", []string{"http"}, "http"}, {"", "api", nil, "!unavailable"},
	} {
		got := ChooseWeb(tt.selected, tt.preferred, tt.ready)
		if got != tt.want {
			t.Errorf("指定 %q，偏好 %q，可用 %v，得到 %q，希望 %q", tt.selected, tt.preferred, tt.ready, got, tt.want)
		}
	}
}
