package learn

import "testing"

func Test427LoadMemory(t *testing.T) {
	before := map[string][]string{"buyer": {"lookup", "label"}, "second": {"lookup"}}
	away := KeepLoaded(before, nil, false)
	if len(away["buyer"]) != 2 || len(away["second"]) != 1 {
		t.Fatal("断线不等于下架")
	}
	away["buyer"][0] = "changed"
	if before["buyer"][0] != "lookup" {
		t.Fatal("不能改动上一份快照")
	}
	next := KeepLoaded(before, []string{"label", "new"}, true)
	if len(next["buyer"]) != 1 || next["buyer"][0] != "label" || len(next["second"]) != 0 {
		t.Fatal("只保留每个人仍在架的名字")
	}
	again := KeepLoaded(next, []string{"label", "lookup"}, true)
	if len(again["buyer"]) != 1 || len(again["second"]) != 0 {
		t.Fatal("重新上架不能自动加载")
	}
	empty := KeepLoaded(before, nil, true)
	if len(empty) != 2 || len(empty["buyer"]) != 0 || len(empty["second"]) != 0 {
		t.Fatal("已确认的空目录必须清掉所有名字")
	}
}
