package team

import "testing"

func TestDeep77Graph(t *testing.T) {
	b := New("desk", 3)
	b.tasks = []Task{{ID: "A", Status: Pending}, {ID: "B", Status: Pending, BlockedBy: []string{"A"}}, {ID: "C", Status: Pending, BlockedBy: []string{"B"}}}
	for _, tc := range []struct {
		id    string
		state string
		edges []string
		want  string
	}{
		{"A", Pending, []string{"C"}, "TEAM_TASK_DEPENDENCY_CYCLE"},
		{"C", Pending, []string{"B", "A"}, ""}, {"A", Deleted, nil, "TEAM_TASK_NOT_FOUND"},
		{"B", Pending, []string{"A", "A"}, "TEAM_INVALID_ARGUMENT"}, {"C", Pending, []string{"D"}, "TEAM_TASK_NOT_FOUND"},
	} {
		got := ""
		if err := b.CheckGraph(Task{ID: tc.id, Status: tc.state, BlockedBy: tc.edges}); err != nil {
			got = err.Code
		}
		t.Logf("%s %s %v → %s", tc.id, tc.state, tc.edges, got)
		if got != tc.want {
			t.Errorf("期望 %s", tc.want)
		}
	}
	if b.tasks[0].Status != Pending || len(b.tasks[0].BlockedBy) != 0 {
		t.Fatal("预检不能改表")
	}
}
