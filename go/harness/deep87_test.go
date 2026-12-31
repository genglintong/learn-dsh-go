package harness

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestDeep87OwnDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		released := false
		out := runWithDeadline(t.Context(), 25, func(ctx context.Context) toolOutcome {
			// Bound a wrong implementation as well. Returning the producer's
			// own result would hide who actually cancelled the request.
			select {
			case <-ctx.Done():
				time.Sleep(7 * time.Millisecond)
			case <-time.After(time.Second):
				return toolOutcome{text: "missed"}
			}
			released = true
			return toolOutcome{code: "SEARCH_ABORTED"}
		})
		if !released || time.Since(start) != 32*time.Millisecond {
			t.Fatal("第 25 毫秒发出停止请求，第 32 毫秒才可交付")
		}
		if out.code != "TOOL_TIMEOUT" || out.text != "Error: tool call timed out after 25ms" || out.detail == nil || out.detail.ErrorName != "ToolTimeoutError" || !out.detail.OmitErrorReason {
			t.Fatal("错误应归于外层执行策略")
		}
		if t.Context().Err() != nil {
			t.Fatal("后处理仍然需要可用的调用者上下文")
		}
	})
}

func TestDeep87ParentWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		foreign := &callBudget{ms: 25}
		p, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		out := runWithDeadline(p, 25, func(ctx context.Context) toolOutcome {
			cancel(foreign)
			time.Sleep(time.Second)
			if context.Cause(ctx) != foreign {
				t.Fatal("最先触发的是调用方的同名错误")
			}
			return toolOutcome{code: ToolAborted}
		})
		if out.code != ToolAborted {
			t.Fatal("外层取消不能误报为本次到期")
		}
	})
}

func TestDeep87OrdinaryResults(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, ms := range []int{0, 100} {
			parent := t.Context()
			var observed context.Context
			out := runWithDeadline(parent, ms, func(ctx context.Context) toolOutcome {
				observed = ctx
				if ms == 0 && ctx != parent {
					t.Error("无预算时无需创建计时器")
				}
				return toolOutcome{code: "INVALID_ARGS"}
			})
			if out.code != "INVALID_ARGS" {
				t.Fatal("校验错误应原样通过")
			}
			if ms > 0 && observed.Err() == nil {
				t.Fatal("正常返回也必须释放本次计时器")
			}
		}
	})
}
