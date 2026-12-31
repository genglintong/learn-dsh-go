package learn

import (
	"testing"
)

func Test138Scope(t *testing.T) {
	global := map[string]string{"goal": "builtin.goal"}
	local := map[string]string{"goal": "custom"}
	if VisibleGoal(global, local, "目标") != "" || VisibleGoal(global, local, "goal") != "goal" {
		t.Fatal("局部覆盖时中文别名不应命中")
	}
	if VisibleGoal(global, nil, "目标") != "goal" {
		t.Fatal("全局目录被改写")
	}
	if VisibleGoal(map[string]string{"task": "builtin.goal", "aim": "builtin.goal"}, nil, "goal") != "aim" {
		t.Fatal("多个候选按名称顺序解析")
	}
	if VisibleGoal(global, nil, "取消") != "" {
		t.Fatal("未知别名")
	}
}
