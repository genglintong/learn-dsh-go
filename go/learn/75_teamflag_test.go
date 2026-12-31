package learn

import "testing"

func Test75BoardChoice(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		facts                             []BoardFact
		inherited                         int
		startup, defaultOn, enabled, save bool
	}{
		{"新建开启", nil, 0, true, true, true, true},
		{"重开不套默认", nil, 0, false, true, false, false},
		{"以前已关闭", []BoardFact{{Mode: "off"}, {TaskRoot: "desk"}}, 0, true, true, false, false},
		{"老任务", []BoardFact{{TaskRoot: "desk"}}, 0, false, false, true, false},
		{"来自别处", []BoardFact{{TaskRoot: "other"}}, 0, false, true, false, false},
		{"新根跳过继承", []BoardFact{{Mode: "on"}}, 1, true, false, false, false},
		{"自己的开关优先", []BoardFact{{Mode: "off"}, {Mode: "on"}}, 1, false, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			on, save := BoardChoice("desk", tc.facts, tc.inherited, tc.startup, tc.defaultOn)
			t.Logf("启用 %v，补写模式 %v", on, save)
			if on != tc.enabled || save != tc.save {
				t.Errorf("期望启用 %v，补写 %v", tc.enabled, tc.save)
			}
		})
	}
}
