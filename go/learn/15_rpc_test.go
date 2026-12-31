package learn

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func Test15RPC(t *testing.T) {
	var sent bytes.Buffer
	c := Connect(strings.NewReader(`{"jsonrpc":"2.0","method":"run/event","params":{}}
{"jsonrpc":"2.0","id":1,"result":"ok"}
{"jsonrpc":"2.0","id":2,"result":null}
`), &sent)
	var notice string
	c.Notify = func(method string, _ json.RawMessage) { notice = method }
	got, err := c.Call("run", map[string]string{"prompt": "hello"})
	if err != nil || string(got) != `"ok"` || notice != "run/event" {
		t.Fatalf("通知与响应需要分路，得到 %s，错误 %v", notice, err)
	}
	got, err = c.Call("shutdown", struct{}{})
	if err != nil || string(got) != "null" || strings.Count(sent.String(), "\n") != 2 {
		t.Fatal("null 是合法结果，逐行写请求")
	}
	for _, line := range []string{`{"jsonrpc":"2.0","id":"1","result":"other"}`, `{"jsonrpc":"2.0","id":1,"error":{}}`, ""} {
		if _, err := Connect(strings.NewReader(line), io.Discard).Call("run", nil); err == nil {
			t.Fatal("不能接受错误的 ID、错误响应或断流")
		}
	}
	t.Log("先收到通知，再收到 id=1 的结果，最后是 id=2 的 null")
}
