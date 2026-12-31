package learn

import (
	"testing"
)

func Test381Note(t *testing.T) {
	if got := LiveNote([]string{"", "查", "库存"}, false); got != "进度\n查库存" {
		t.Errorf("%q", got)
	}
	if got := LiveNote([]string{"查", "库存\n"}, true); got != "进度\n查库存\n" {
		t.Errorf("%q", got)
	}
	if got := LiveNote([]string{"店"}, true); got != "进度\n店\n" {
		t.Errorf("%q", got)
	}
	if got := LiveNote(nil, true); got != "" {
		t.Error(got)
	}
}
