package sessionexport

import (
	"testing"
)

func TestDeep144Turns(t *testing.T) {
	call := func(id string) Object {
		return Object{"type": "tool/call", "data": Object{"callId": id, "name": id, "arguments": "{}"}}
	}
	result := func(id string) Object {
		return Object{"type": "tool/result", "surfaceOp": "append", "data": Object{"message": Object{"toolCallId": id, "content": []any{Object{"type": "text", "text": id + "!"}}}}}
	}
	group := collectTurns([]Object{call("a"), call("b"), result("b"), result("a"), {"type": "turn/end"}, result("b")})
	if len(group) != 2 || len(group[0].rows) != 2 || len(group[1].rows) != 1 {
		t.Fatal("turn boundaries")
	}
	if group[0].rows[0].body != "a!" || group[0].rows[1].body != "b!" || group[1].rows[0].name != "unknown" {
		t.Fatal("call IDs crossed turns")
	}
}
