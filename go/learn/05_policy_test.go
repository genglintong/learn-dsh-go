package learn

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func Test05Policy(t *testing.T) {
	names := []string{"catalog_status"}
	p := Permit(names...)
	names[0] = "catalog_total"
	p.Visible()[0] = "catalog_total"
	n := 0
	guarded := p.Guard(func(c Call) string { n++; return Catalog(c) })
	got, err := Loop(t.Context(), ModelFunc(report), guarded, nil, "report 3", 2)
	if err != nil || len(got) != 5 || got[4].Text != "catalog:ok | tool_denied" || n != 1 {
		t.Fatalf("越权调用不得进入工具体。实际执行 %d 次，错误 %v", n, err)
	}
	if guarded(Call{ID: "extra", Name: "catalog_total"}) != "tool_denied" {
		t.Fatal("应先过授权再解析参数")
	}
	t.Log("声明 1 个工具 → 模型请求 2 个 → 只进入 1 个工具体")
}

// Test05Replay uses the same two requests as the pinned DSH loop and both CLIs.
// Check at the receiving side. A final sentence cannot prove message order.
func Test05Replay(t *testing.T) {
	data, err := os.ReadFile("../../tests/fixtures/turn.json")
	if err != nil {
		t.Fatal(err)
	}
	var sample struct {
		Prompt string
		Calls  []Call
		Cases  []struct {
			Profile          string
			Visible, Entered []string
			Replies          []struct{ ID, Course, Original string }
		}
	}
	if err := json.Unmarshal(data, &sample); err != nil {
		t.Fatal(err)
	}
	if len(sample.Cases) != 2 || sample.Cases[0].Profile != "default" || sample.Cases[1].Profile != "status-only" || len(sample.Calls) != 2 {
		t.Fatal("需要两种权限和两次工具调用")
	}
	// Compact the JSON so indentation in the fixture has no effect.
	wantCalls, err := json.Marshal(sample.Calls)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range sample.Cases {
		t.Run(row.Profile, func(t *testing.T) {
			policy := Permit("catalog_status", "catalog_total")
			if row.Profile == "status-only" {
				policy = Permit("catalog_status")
			}
			if !slices.Equal(policy.Visible(), row.Visible) || len(row.Replies) != 2 {
				t.Fatal("先核对清单。无论清单里有几项，模型都要求执行两次")
			}
			var entered []string
			guarded := policy.Guard(func(c Call) string {
				entered = append(entered, c.Name)
				return Catalog(c)
			})
			requests := 0
			model := ModelFunc(func(_ context.Context, in []Message) (Message, error) {
				requests++
				if len(in) == 0 || in[0].Role != "user" || in[0].Text != sample.Prompt {
					t.Fatal("请求应始终保留最初的用户消息")
				}
				if requests == 1 && len(in) == 1 {
					return Message{Role: "assistant", Calls: reportCalls()}, nil
				}
				if requests != 2 || len(in) != 4 || in[1].Role != "assistant" || len(in[1].Calls) != 2 {
					t.Fatal("第二次请求应包含用户、助手和两条工具消息")
				}
				gotCalls, err := json.Marshal(in[1].Calls)
				if err != nil || !bytes.Equal(gotCalls, wantCalls) {
					t.Fatal("检查助手消息中的调用编号、名字、参数和顺序")
				}
				for i, want := range row.Replies {
					result := in[i+2]
					if result.Role != "tool" || result.ReplyTo != in[1].Calls[i].ID || result.ReplyTo != want.ID || result.Text != want.Course {
						t.Fatalf("%s 应收到 %s。检查拒绝路径是否也按原 ID 回填", want.ID, want.Course)
					}
					t.Logf("%s → Go %s ｜原版样本 %s", want.ID, result.Text, want.Original)
				}
				return Message{Role: "assistant", Text: "done"}, nil
			})
			out, err := Loop(t.Context(), model, guarded, nil, sample.Prompt, 2)
			if err != nil || requests != 2 || len(out) != 5 || out[4].Text != "done" {
				t.Fatalf("期望两次请求、五条历史，实际请求 %d 次、历史 %d 条，错误 %v", requests, len(out), err)
			}
			if !slices.Equal(entered, row.Entered) {
				t.Fatalf("进入了 %v，应进入 %v。回填后改文字无法撤销副作用", entered, row.Entered)
			}
		})
	}
}
