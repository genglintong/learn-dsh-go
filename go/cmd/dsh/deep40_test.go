package main

import (
	"slices"
	"testing"
)

func TestDeep40CleanReplacement(t *testing.T) {
	for _, rank := range []int{0, 1, 2} {
		decision := sdkHookDecision{rank: rank, reason: "inspect", hints: []string{"review"}}
		got := decision.review()
		if !slices.Equal(got.Context, decision.hints) {
			t.Fatal("放行和拦截都能携带提示")
		}
		if rank < 2 && got.Replacement != nil {
			t.Fatal("事后询问不应触发再次审批")
		}
		if rank == 2 {
			r := got.Replacement
			if r == nil || r.Text != "inspect" || r.Code != "HOOK_BLOCKED" || r.ErrorName != "HookError" || !r.OmitErrorReason || r.Meta != nil {
				t.Fatal("后置拒绝要独立构造含纠正意见的结果")
			}
		}
	}
	r := sdkHookDecision{rank: 2}.review().Replacement
	if r == nil || r.Text != "blocked by PostToolUse hook" {
		t.Fatal("缺少默认反馈")
	}
}
