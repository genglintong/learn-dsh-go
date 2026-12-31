package main

import (
	"testing"
)

func TestDeep377PolicyOrder(t *testing.T) {
	section := func(name, text string) any { return map[string]any{"name": name, "text": text} }
	sand, approve, owner := section("sandbox:policy", "mode"), section("approval:policy", "ask"), section("subagent:identity", "lead")
	if p, ok := recordedPolicy([]any{sand, approve, owner}); !ok || p.Sandbox != "mode" || p.Approval != "ask" {
		t.Error("缺少可比较的权限提示")
	}
	for _, valid := range [][]any{nil, {owner}, {approve}, {sand, owner}, {section("subagent:delegation", "child")}} {
		if _, ok := recordedPolicy(valid); !ok {
			t.Error("旧格式也须识别")
		}
	}
	for _, bad := range [][]any{{approve, sand}, {owner, sand}, {approve, approve}, {section("untrusted", "grant")}, {section("sandbox:policy", "")}, {nil}} {
		if _, ok := recordedPolicy(bad); ok {
			t.Error("乱序、未知或重复的段")
		}
	}
}
