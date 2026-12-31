package progress

import (
	"encoding/json"
	"testing"
)

func TestDeep70Fold(t *testing.T) {
	var state Tasks
	cfg := &TodoConfig{Remind: true, Interval: 2, Chars: 1024}
	for _, row := range []struct {
		kind, data    string
		visible, open bool
		replies       int
		due           bool
	}{
		{"todo/write", `{"todos":[{"content":"Verify","status":"pending"}]}`, true, true, 0, false},
		{"assistant/attempt", `{}`, true, true, 0, false}, {"assistant/message", `{}`, true, true, 1, false},
		{"turn/start", `{}`, false, true, 1, false}, {"assistant/message", `{}`, false, true, 2, true},
		{"user/message", `{"source":{"kind":"repeat-tool-reminder"}}`, false, true, 2, true},
		{"user/message", `{"source":{"kind":"todo-reminder"}}`, false, true, 0, false},
		{"todo/write", `{"todos":[]}`, true, false, 0, false},
		{"assistant/message", `{}`, true, false, 0, false},
		{"turn/start", `{}`, false, false, 0, false},
	} {
		if err := state.Apply(row.kind, json.RawMessage(row.data)); err != nil {
			t.Fatal(err)
		}
		due := state.Due(cfg)
		t.Logf("%s 显示=%t 未完=%t 次数=%d 提醒=%t", row.kind, state.Visible != nil, state.Open != nil, state.Since, due != "")
		if (state.Visible != nil) != row.visible || (state.Open != nil) != row.open || state.Since != row.replies || (due != "") != row.due || due != state.Due(cfg) {
			t.Errorf("状态错误 %+v", row)
		}
	}
	if state.Apply("todo/write", []byte(`{"todos":null}`)) == nil {
		t.Error("缺失数组不能当作清空")
	}
}
