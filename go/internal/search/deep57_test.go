package search

import (
	"slices"
	"strings"
	"testing"
)

func TestDeep57ArgumentBoundaries(t *testing.T) {
	grep := Args("grep", Input{Pattern: "--files | word", Path: "-strange dir", Include: "*.{go,ts}"})
	t.Logf("grep argv = %q", grep)
	want := []string{"--no-config", "--json", "--regexp=--files | word", "--glob=*.{go,ts}", "--", "-strange dir"}
	if !slices.Equal(grep, want) {
		t.Errorf("want %q", want)
	}
	for _, tc := range []struct {
		pattern, path string
		pruned        bool
	}{
		{"src/pkg/src/*.go", "", true}, {"*.go", "", false}, {"src/**/main.go", "", false},
		{".git/hooks/*", "", false}, {"pkg/*.go", "-here", false}, {strings.Repeat("a", 8192) + "/*", "", false},
	} {
		args := Args("glob", Input{Pattern: tc.pattern, Path: tc.path})
		if len(tc.pattern) < 50 {
			t.Logf("glob argv = %q", args)
		}
		if slices.Contains(args, "--glob=!**") != tc.pruned || tc.pruned && !slices.Contains(args, "--glob={src,pkg}/") {
			t.Error("裁剪范围不符")
		}
		for _, pair := range []string{"--no-config", "--files", "--glob=" + tc.pattern, "--sort=modified", "--no-ignore", "--hidden", "--glob=!**/.git", "--glob=!**/.git/**", "--glob=!**/.sl/**"} {
			if !slices.Contains(args, pair) {
				t.Errorf("缺少 %q", pair[:min(32, len(pair))])
			}
		}
		if tc.path != "" && (len(args) < 2 || !slices.Equal(args[len(args)-2:], []string{"--", tc.path})) {
			t.Error("目录丢失或被解释为选项")
		}
	}
}
