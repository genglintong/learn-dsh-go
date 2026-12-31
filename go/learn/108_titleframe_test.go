package learn

import (
	"testing"
)

func Test108FrameTitle(t *testing.T) {
	input := "铅笔\n\"价\" <&>"
	want := "Generate the session title from this JSON array of human messages:\n" + `[{"seq":5,"text":"铅笔\n\"价\" <&>"}]`
	if s, ok := FrameTitle(5, input, len(want)); !ok || s != want {
		t.Fatalf("预算刚好应放行完整帧，得到 %q", s)
	}
	if s, ok := FrameTitle(5, input, len(want)-1); ok || s != "" {
		t.Fatal("不得丢掉数组末尾以适应预算")
	}
}
