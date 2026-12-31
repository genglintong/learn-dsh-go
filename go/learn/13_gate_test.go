package learn

import (
	"context"
	"dsh-lesson/harness"
	"errors"
	"strings"
	"testing"
)

func Test13Gate(t *testing.T) {
	w := harness.NewWorkbench()
	reg, err := harness.NewSDKRegistry("", w.Tools()...)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	gate := EditGate(func(_ context.Context, path string) bool {
		n++
		if path != "price.go" {
			t.Errorf("审批目标不符")
		}
		return false
	})
	app := harness.App{Registry: reg, Model: harness.Scripted{}, Rounds: 4}
	result, err := app.RunSDKObserved(t.Context(), "fix total", "demo", harness.SDKTurn{BeforeTool: gate})
	src, _ := w.Source("price.go")
	if err != nil || n != 1 || result.Text != "repair incomplete" || !strings.Contains(src, "return q + 7") {
		t.Fatalf("应只问一次且拒绝后保持原文，次数 %d，错误 %v", n, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = gate(ctx, harness.ToolCall{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("已取消的请求不得进入审批")
	}
	if denied, err := gate(t.Context(), harness.ToolCall{Function: harness.ToolFunction{Name: "other"}}, nil); err != nil || denied == nil {
		t.Fatal("未识别工具应拒绝")
	}
	decisions := 0
	once := EditGate(func(context.Context, string) bool { decisions++; return decisions == 1 })
	call := harness.ToolCall{Function: harness.ToolFunction{Name: "write"}}
	args := map[string]any{"file_path": "price.go"}
	if out, err := once(t.Context(), call, args); out != nil || err != nil {
		t.Fatal("允许这一次写入")
	}
	if out, err := once(t.Context(), call, args); out == nil || out.Code != "approval_denied" || err != nil || decisions != 2 {
		t.Fatal("下一次写入必须重新确认")
	}
	if out, err := EditGate(nil)(t.Context(), call, args); out == nil || err != nil {
		t.Fatal("缺少审批人时不能默认同意")
	}
	t.Log("读文件无需审批，拒绝 edit 后模型只收到失败结果")
}
