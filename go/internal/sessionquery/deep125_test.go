package sessionquery

import (
	"testing"
)

func TestDeep125Projection(t *testing.T) {
	blocks := []any{Object{"type": "reasoning", "text": "unused"}, Object{"type": "text", "text": " apple "}, Object{"type": "tool-call", "name": "read", "arguments": "{}"}}
	for _, c := range []struct {
		kind string
		data Object
		want string
	}{
		{"assistant/message", Object{"message": Object{"content": blocks}}, "apple\nread\n{}"},
		{"tool/result", Object{"error": Object{"name": "Denied", "code": "STOP", "message": "unused"}}, "Denied\nSTOP"},
		{"todo/write", Object{"todos": []any{Object{"status": "pending", "content": "task"}}}, "pending\ntask"},
		{"turn/end", Object{"reason": Object{"kind": "completed"}}, ""},
		{"unknown", Object{"content": blocks}, ""},
	} {
		if got := Extract(Object{"type": c.kind, "data": c.data}); got != c.want {
			t.Error(c.kind, got)
		}
	}
}
