package mcp

import (
	"strings"
	"testing"
)

func TestDeep92TwoNamesOnePrefix(t *testing.T) {
	if PublicName("shop", "lookup") != "mcp__shop__lookup" {
		t.Fatal("ordinary name changed")
	}
	a, b := PublicName("shop", "label.price"), PublicName("shop", "label_price")
	if a != "mcp__shop__label_price_c0a67b5e8457" || a == b {
		t.Fatal("normalization lost the original remote name")
	}
	first, second := strings.Repeat("pen", 44), strings.Repeat("pen", 44)+"s"
	if x, y := PublicName("shop", first), PublicName("shop", second); len(x) != 64 || len(y) != 64 || x == y {
		t.Fatal("name length or distinct suffix")
	}
}
