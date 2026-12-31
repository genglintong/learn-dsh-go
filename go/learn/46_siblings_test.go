package learn

import (
	"slices"
	"testing"
)

func Test46OnePerDirectory(t *testing.T) {
	files := []GuideFile{
		{"user-global", "AGENTS.md", " run "}, {"agents-global", "AGENTS.md", "run\n"},
		{".", "AGENTS.md", "run"}, {".", "CLAUDE.md", "run "},
		{"ui", "AGENTS.md", "run"}, {"ui", "CLAUDE.md", "run fast"},
	}
	got := GuideFiles(files)
	if !slices.Equal(got, []GuideFile{files[0], files[2], files[4], files[5]}) {
		t.Fatalf("保留的四份原文是 %q", got)
	}
	t.Log(got)
}

func Test46LiteralProjectName(t *testing.T) {
	got := GuideFiles([]GuideFile{{"agents-global", "AGENTS.md", "ok"}, {"./agents-global", "AGENTS.md", "ok"}})
	if len(got) != 2 {
		t.Fatalf("同名项目目录不属于全局，得到 %v", got)
	}
}
