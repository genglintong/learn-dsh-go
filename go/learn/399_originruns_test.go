package learn

import (
	"slices"
	"testing"
)

func Test399SourceRuns(t *testing.T) {
	got := SourceRuns([]string{"shop", "shop", "shop+home", "shop"})
	want := []SourceRun{{"shop", 2}, {"shop+home", 1}, {"shop", 1}}
	if !slices.Equal(got, want) {
		t.Errorf("不能跨过中间的行合并来源，得到 %v", got)
	}
	if len(SourceRuns(nil)) != 0 {
		t.Error("空树没有幽灵标签")
	}
	if got := SourceRuns([]string{"A", "B", "B"}); !slices.Equal(got, []SourceRun{{"A", 1}, {"B", 2}}) {
		t.Error("最后一段也要交付")
	}
}
