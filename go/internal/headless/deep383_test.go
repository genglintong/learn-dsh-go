package headless

import (
	"testing"
)

func TestDeep383Message(t *testing.T) {
	x := newSampleRun(t)
	for _, blocks := range [][]any{{Fields{"type": "reasoning", "text": "草稿"}, Fields{"type": "text", "text": "七"}, Fields{"type": "text", "text": "件"}}, {Fields{"type": "tool-call"}}} {
		if err := x.p.assistant(Fields{"message": Fields{"content": blocks}}); err != nil {
			t.Fatal(err)
		}
	}
	if x.p.text != "七件" {
		t.Error("只保留最后一条可见回答")
	}
	if len(x.rows()) != 6 {
		t.Error("一条进度和两个文本块单独发布")
	}
}
