package learn

import (
	"slices"
	"testing"
)

func Test390ArgumentPrefix(t *testing.T) {
	words := []string{"--patch=a.yml", "--patch", "b.yml", "--json", "--patch", "literal"}
	patches, tail, ok := ArgumentPrefix(words)
	if !ok || !slices.Equal(patches, []string{"a.yml", "b.yml"}) || !slices.Equal(tail, words[3:]) {
		t.Error("读到 --json 立即停，后面的 --patch 原样保留")
	}
	patches, tail, ok = ArgumentPrefix([]string{"--patch", "--help"})
	if !ok || len(tail) != 0 || !slices.Equal(patches, []string{"--help"}) {
		t.Error("值即使以横线开头也只消费一个")
	}
	for _, words := range [][]string{{"--patch"}, {"--patch=a", "--patch="}} {
		if p, _, ok := ArgumentPrefix(words); ok || len(p) != 0 {
			t.Error("有缺值时不能给调用者一半结果")
		}
	}
}
