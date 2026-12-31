package harness

import "testing"

func TestDeep425NarrowCalls(t *testing.T) {
	writeCount := 0
	read := Tool{Definition: definition("read", "read a price", nil), Run: func(map[string]any) (string, bool) { return "12", true }}
	write := Tool{Definition: definition("write", "change a price", nil), Run: func(map[string]any) (string, bool) { writeCount++; return "changed", true }}
	full, e := NewSDKRegistry("", write, read)
	if e != nil {
		t.Fatal(e)
	}
	restricted := full.Restrict([]string{"read", "unknown"})
	defs := restricted.Definitions()
	if len(defs) != 1 || defs[0].Function.Name != "read" {
		t.Fatal("目录只应展示已注册且允许的 read")
	}
	call := func(name string) ToolCall {
		return ToolCall{ID: "one", Type: "function", Function: ToolFunction{Name: name, Arguments: "{}"}}
	}
	if _, code := restricted.Dispatch(call("write")); code != "UNKNOWN_TOOL" || writeCount != 0 {
		t.Fatal("隐藏目录仍能执行写入，检查分发表")
	}
	if got, code := restricted.Dispatch(call("read")); code != "" || got != "12" {
		t.Fatal("读工具应保留")
	}
	if _, code := full.Dispatch(call("write")); code != "" || writeCount != 1 {
		t.Fatal("缩小本步可调用范围不应破坏上一份注册表")
	}
}
