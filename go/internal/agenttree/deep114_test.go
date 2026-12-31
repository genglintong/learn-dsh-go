package agenttree

import "testing"

func TestDeep114ToolSetting(t *testing.T) {
	zero, two, managed := 0, 2, -1
	base := Policy{}
	if base.Max("spawn") != 1 || !base.Exceeded("fork", 1) {
		t.Fatal("默认一层")
	}
	p := Policy{Shared: &two, Spawn: &zero, Fork: &managed}
	if p.Max("spawn") != 0 || !p.Exceeded("spawn", 0) || p.Exceeded("fork", 300) {
		t.Fatal("显式零与提供方管理不能混淆")
	}
	p.Spawn = nil
	if p.Exceeded("spawn", 1) || !p.Exceeded("spawn", 2) {
		t.Fatal("没指定时才继承共享值")
	}
}
