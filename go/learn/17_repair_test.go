package learn

import (
	"context"
	"dsh-lesson/harness"
	"errors"
	"slices"
	"testing"
)

type pretender struct{}

func (pretender) Complete(context.Context, []harness.Message, []harness.ToolDefinition) (harness.Message, error) {
	return harness.Message{Role: "assistant", Content: "verified: return q * 7"}, nil
}

func Test17Repair(t *testing.T) {
	if _, err := CheckPrice(t.Context(), fixed+"// extra"); err == nil {
		t.Fatal("不得编译白名单以外的程序")
	}
	if err := Repair(t.Context(), pretender{}, "fix total", nil); !errors.Is(err, ErrUnverified) {
		t.Fatalf("没有改代码却声称成功，得到 %v", err)
	}
	var sequence []string
	err := Repair(t.Context(), harness.Scripted{}, "fix total", func(e harness.Event) error {
		if e.Type == "tool.result" {
			sequence = append(sequence, e.Tool)
		}
		return nil
	})
	if err != nil || !slices.Equal(sequence, []string{"read", "edit", "read"}) {
		t.Fatalf("执行顺序 %v，错误 %v", sequence, err)
	}
	t.Log("Go 测试先失败 → 读 → 改 → 复读 → 用同一套测试核对 1、3、100")
}
