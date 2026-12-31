package learn

import (
	"slices"
	"testing"
)

func Test37Pending(t *testing.T) {
	calls := []ToolAttempt{{"save", 18, false}, {"finished", 19, true}, {"notify", 0, false}}
	want := []MissingResult{{"save", 18, "TOOL_OUTCOME_UNKNOWN"}, {"notify", 0, "TOOL_NOT_STARTED"}}
	if got := CloseCalls(calls); !slices.Equal(got, want) {
		t.Errorf("调用次序、来源序号或错误分类不对，得到 %+v", got)
	}
	if calls[0].Settled {
		t.Error("想好补哪些记录，还没有真正落盘")
	}
}

func Test37Balanced(t *testing.T) {
	if len(CloseCalls([]ToolAttempt{{"save", 18, true}})) != 0 {
		t.Error("有结果的调用不应再补")
	}
}
