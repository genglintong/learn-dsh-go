package spill

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDeep65FitText(t *testing.T) {
	for _, text := range []string{"abc😀xyz", "😀中😀A", "a😀b中a", "X中😀end", ""} {
		for cap := 0; cap <= 10; cap++ {
			for _, tail := range []bool{false, true} {
				got := FitText(text, cap, tail)
				var want string
				for pos := range text + "!" {
					part := text[:pos]
					if tail {
						part = text[pos:]
					}
					if Price(Block{Text: part}) <= cap && len(part) > len(want) {
						want = part
					}
				}
				if cap == 5 {
					t.Logf("cap=5 %q tail=%v → %q", text, tail, got)
				}
				if got != want || !utf8.ValidString(got) || !strings.Contains(text, got) {
					t.Errorf("预算 %d 后缀 %v want %q got %q", cap, tail, want, got)
				}
			}
		}
	}
	if Price(Block{Text: "X中😀"}) != 5 || Price(Block{Text: "abc😀"}) != 6 || Price(Block{Image: &Picture{Tokens: 32}}) != 32 {
		t.Error("按块计量出错")
	}
}
