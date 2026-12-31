package learn

import (
	"strings"
	"testing"
)

func Test235Badge(t *testing.T) {
	pair := "e\u0301"
	if SafeBadge(" "+strings.Repeat(pair, 12)+" ") != strings.Repeat(pair, 12) {
		t.Fatal("组合字符应看成一个字素")
	}
	for _, bad := range []string{"line\n", "abc\u202e", strings.Repeat(pair, 13), "  "} {
		if SafeBadge(bad) != "" {
			t.Fatal("丢弃有歧义或太长的标签")
		}
	}
}
