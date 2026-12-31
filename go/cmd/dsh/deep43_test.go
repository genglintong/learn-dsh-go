package main

import "testing"

func TestDeep43HookOrder(t *testing.T) {
	for _, tc := range []struct {
		point                string
		step                 int
		active, answered, ok bool
	}{
		{userPromptSubmit, 0, false, false, true},
		{userPromptSubmit, 1, true, true, false},
		{preToolUse, 1, true, true, true},
		{postToolUse, 1, true, false, false},
		{hookStop, 0, false, false, false},
		{hookStop, 1, true, true, false},
		{hookStop, 1, false, false, true},
	} {
		open := sdkOpenTurn{turn: 1, step: tc.step, stepActive: tc.active, answered: tc.answered}
		event, err := newSDKEvent(1, "hook/result", map[string]any{"turn": 1, "point": tc.point})
		if err != nil {
			t.Fatal(err)
		}
		if (open.observeHook(event) == nil) != tc.ok {
			t.Fatalf("检查点 %s 接受时机不对", tc.point)
		}
		if open.allowHookInput != (tc.ok && tc.point == userPromptSubmit) {
			t.Fatal("只有提交检查会直接添加本步输入")
		}
		wrong, _ := newSDKEvent(2, "hook/invoked", map[string]any{"turn": 9, "point": tc.point})
		if open.observeHook(wrong) == nil {
			t.Fatal("错误回合不得通过")
		}
	}
}
