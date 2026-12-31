package learn

import (
	"dsh-lesson/harness"
	"slices"
	"testing"
)

func Test08Trace(t *testing.T) {
	r := &Recorder{Inner: harness.Scripted{}}
	registry, err := harness.NewRegistry("status-only")
	if err != nil {
		t.Fatal(err)
	}
	real, err := harness.Run(t.Context(), r, registry, nil, "report 3", 2)
	if err != nil {
		t.Fatal(err)
	}
	p := Permit("catalog_status")
	mini, err := Loop(t.Context(), ModelFunc(report), p.Guard(Catalog), nil, "report 3", 2)
	if err != nil || len(mini) != 5 || real.Text != mini[4].Text || len(real.Events) != 8 {
		t.Fatal("教学循环与项目循环没有得到同一答案或事件数错误")
	}
	if len(r.Steps) != 2 {
		t.Fatalf("要观察两次模型调用，得到 %d 次", len(r.Steps))
	}
	if !slices.Equal(r.Steps[0].Tools, []string{"catalog_status"}) || len(r.Steps[0].Requests) != 2 {
		t.Fatal("区分暴露给模型的工具和模型请求的工具")
	}
	if !slices.Equal(r.Steps[1].Roles, []string{"user", "assistant", "tool · call-1", "tool · call-2"}) {
		t.Fatalf("第二次请求的角色或关联 ID 不符：%v", r.Steps[1].Roles)
	}
	t.Logf("第 2 次请求 %v → %s", r.Steps[1].Roles, real.Text)
}

// With no prior history a complete transcript and the current turn have
// the same length. A third request exposes the cost of confusing them.
func Test08Delta(t *testing.T) {
	registry, err := harness.NewRegistry("status-only")
	if err != nil {
		t.Fatal(err)
	}
	run := func(model harness.Model, history []harness.Message, prompt string) harness.Draft {
		t.Helper()
		draft, err := harness.Run(t.Context(), model, registry, history, prompt, 2)
		if err != nil {
			t.Fatal(err)
		}
		return draft
	}
	model := harness.Scripted{}
	first := run(model, nil, "remember 7")
	r := &Recorder{Inner: model}
	second := run(r, first.Messages, "recall")
	if len(r.Steps) != 1 || !slices.Equal(r.Steps[0].Roles, []string{"user", "assistant", "user"}) {
		t.Fatal("第二回合请求应有旧的两条消息和新的问题")
	}
	if len(first.Messages) != 2 || len(second.Messages) != 2 || second.Messages[0].Content != "recall" || second.Text != "recall: 7" {
		t.Fatal("第二回合能读旧消息，草稿只含新的问答")
	}
	// Wrong: a reply containing 7 is not the user's original remember instruction.
	lost := run(model, second.Messages, "recall")
	history := append(slices.Clone(first.Messages), second.Messages...)
	kept := run(model, history, "recall")
	if lost.Text != "recall: (empty)" || kept.Text != "recall: 7" {
		t.Fatal("用两种历史发同一个问题，应当只有拼回完整历史的那一次记住单价")
	}
	t.Logf("旧历史 %d → 第二回合请求 %d → 新增 %d → 合并 %d", len(first.Messages), len(r.Steps[0].Roles), len(second.Messages), len(history))
	t.Logf("只传新增得到 %q，合并后得到 %q", lost.Text, kept.Text)
}
