package learn

import "testing"

func Test11Window(t *testing.T) {
	app, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"hello", "report 3", "bye"} {
		if _, err = app.Run(t.Context(), q, ""); err != nil {
			t.Fatal(err)
		}
	}
	all, err := app.Replay("demo")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ budget, size int }{{2, 2}, {6, 2}, {7, 7}, {9, 9}} {
		view, err := Window(all, tc.budget)
		if err != nil || len(view) != tc.size || view[0].Role != "user" {
			t.Errorf("预算 %d，期望保留 %d 条，实际 %d，错误 %v", tc.budget, tc.size, len(view), err)
		}
	}
	if _, err = Window(all, 1); err == nil {
		t.Fatal("最后一轮放不下，需要明确失败")
	}
	if len(all) != 3 || len(all[1].Messages) != 5 {
		t.Fatal("不能删去原始日志")
	}
	t.Log("回合大小 [2 5 2] → 预算 6 只能保留 2；预算 7 能保留 7")
}
