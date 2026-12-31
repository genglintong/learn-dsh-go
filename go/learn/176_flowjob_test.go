package learn

import (
	"testing"
)

func Test176Claim(t *testing.T) {
	open := []string{"A", "B", "A"}
	if ClaimJob("A", open, 2) || ClaimJob("C", nil, 0) {
		t.Fatal("超过上限")
	}
	if !ClaimJob("B", open, 2) || !ClaimJob("C", open, 1) {
		t.Fatal("不能混用别人的名额")
	}
}
