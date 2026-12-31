package learn

import (
	"testing"
)

func Test239Epoch(t *testing.T) {
	if !ReuseListing("a", "a", 1, 1) {
		t.Fatal("同一作用域应命中")
	}
	if ReuseListing("a", "b", 1, 1) || ReuseListing("a", "a", 1, 2) || ReuseListing("a", "a", 0, 0) {
		t.Fatal("换来源或退出后不应命中")
	}
}
