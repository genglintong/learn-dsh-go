package learn

import (
	"slices"
	"testing"
)

func Test371Rollback(t *testing.T) {
	list := []string{"stock", "cart"}
	live := map[string]bool{"stock": true}
	if got := RestoreBatch(list, live, ""); !slices.Equal(got, []string{"stop-new stock", "restore stock", "restore cart"}) {
		t.Error(got)
	}
	if got := RestoreBatch(list, live, "stock"); !slices.Equal(got, []string{"stop-new stock", "inactive stock", "restore cart"}) {
		t.Error(got)
	}
	if got := RestoreBatch(nil, live, ""); len(got) > 0 {
		t.Error(got)
	}
}
