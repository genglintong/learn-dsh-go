package acp

import (
	"encoding/json"
	"testing"
)

func TestDeep440Reply(t *testing.T) {
	for _, test := range []struct{ out, id, err, want string }{
		{"selected", "allow-once", "", "allowed-once"}, {"cancelled", "allow-once", "", "cancelled"}, {"selected", "always", "", "rejected"}, {"selected", "allow-once", "{}", "rejected"},
	} {
		a, b := make(chan string, 2), make(chan string, 2)
		s := server{pending: map[string]chan string{"r1": a, "r2": b}}
		f := frame{ID: json.RawMessage(`"r1"`), Result: Fields{"outcome": Fields{"outcome": test.out, "optionId": test.id}}, Error: json.RawMessage(test.err)}
		s.receive(f)
		s.receive(f)
		if len(a) != 1 || len(b) != 0 || len(s.pending) != 1 || s.pending["r2"] != b {
			t.Fatal("回包路由或去重错误")
		}
		if got := <-a; got != test.want {
			t.Fatalf("选择 %q 实际 %s", test.id, got)
		}
	}
}
