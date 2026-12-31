package learn

import (
	"testing"
)

func Test343Installed(t *testing.T) {
	old := map[string]string{"apple": "1"}
	next := map[string]string{"apple": "1", "pear": "2"}
	if ChangedDependency(old, next, "apple") != "pear" {
		t.Fatal("优先检查实际变化")
	}
	if ChangedDependency(old, old, "apple") != "apple" || ChangedDependency(old, old, "other") != "" {
		t.Fatal("只有确知身份才能重装")
	}
	next["apple"] = "2"
	if ChangedDependency(old, next, "apple") != "" {
		t.Fatal("多个变化不得猜测")
	}
}
