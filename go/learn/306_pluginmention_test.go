package learn

import (
	"testing"
)

func Test306Span(t *testing.T) {
	prefix := "🥝 "
	markup := "@[苹果](dsh-plugin:box)"
	a, b := MentionSpan(prefix, markup)
	if a != 3 || b-a != len([]rune(markup)) {
		t.Fatal("浏览器下标按 UTF-16 计算", a, b)
	}
	if a, b = MentionSpan("货架", "🥝"); a != 2 || b != 4 {
		t.Fatal("结束位置不含末尾", a, b)
	}
}
