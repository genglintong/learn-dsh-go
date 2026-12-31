package learn

import (
	"slices"
	"testing"
)

func Test217Overlay(t *testing.T) {
	base := []string{"size=M", "tone=red"}
	got := OverlayPairs(base, []string{"tone = blue", "style=a=b", "size=L", "ignored", "=empty"})
	if !slices.Equal(got, []string{"size=L", "tone=blue", "style=a=b"}) || base[0] != "size=M" {
		t.Fatal("覆盖值，保留位置和原输入")
	}
}
