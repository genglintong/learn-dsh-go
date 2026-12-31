package learn

import "testing"

func Test77BlockerLoop(t *testing.T) {
	graph := map[string][]string{"A": {}, "B": {"A"}, "C": {"B"}, "D": {"A"}}
	for _, c := range []struct {
		id   string
		list []string
		bad  bool
	}{
		{"A", []string{"C"}, true}, {"A", []string{"A"}, true}, {"C", []string{"A", "B"}, false},
		{"A", []string{"X", "C"}, true}, {"B", nil, false}, {"B", []string{"D"}, false},
	} {
		closed := BlockerLoop(graph, c.id, c.list)
		t.Logf("%s 等 %v，闭环 %v", c.id, c.list, closed)
		if closed != c.bad {
			t.Errorf("期望闭环 %v", c.bad)
		}
		if len(graph["A"]) != 0 || graph["B"][0] != "A" {
			t.Fatal("预检不能修改原依赖")
		}
	}
}
