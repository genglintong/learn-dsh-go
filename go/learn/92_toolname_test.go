package learn

import (
	"strings"
	"testing"
)

func Test92Names(t *testing.T) {
	if ExposedName("shop", "lookup") != "mcp__shop__lookup" {
		t.Fatal("valid name changed")
	}
	if ExposedName("shop", "label.price") != "mcp__shop__label_price_c0a67b5e8457" {
		t.Fatal("expected a disambiguating suffix")
	}
	long := strings.Repeat("a", 90)
	if x, y := ExposedName("shop", long), ExposedName("shop", long+"b"); x == y || len(x) != 64 || len(y) != 64 {
		t.Fatal("truncation collision")
	}
}
