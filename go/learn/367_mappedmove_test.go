package learn

import (
	"testing"
)

func Test367Mapping(t *testing.T) {
	old := map[string]string{"stock": "one", "cart": "two"}
	if !MovedBundle(old, map[string]string{"stock": "new"}) {
		t.Error("同名包移动")
	}
	if MovedBundle(old, map[string]string{"cart": "two", "other": "three"}) || MovedBundle(old, nil) {
		t.Error("增删可继续")
	}
}
