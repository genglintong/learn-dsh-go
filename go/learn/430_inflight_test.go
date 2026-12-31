package learn

import "testing"

func Test430InFlight(t *testing.T) {
	var live *LabelEdition
	prints := 0
	newer := &LabelEdition{Print: func() (int, bool) { prints++; return prints, true }, Render: func(int) string { return "new" }}
	original := &LabelEdition{Print: func() (int, bool) { prints++; live = newer; return prints, true },
		Render: func(n int) string {
			if n != 1 {
				t.Fatal("重复打印")
			}
			return "old"
		}}
	live = original
	current := func() *LabelEdition { return live }
	if value, ok := FinishLabel(original, current); !ok || value != "old" || prints != 1 {
		t.Fatal("在途调用按原定义结算一次")
	}
	if _, ok := FinishLabel(original, current); ok || prints != 1 {
		t.Fatal("下一次不能沿用旧定义")
	}
	if value, ok := FinishLabel(newer, current); !ok || value != "new" || prints != 2 {
		t.Fatal("新请求应按新定义打印")
	}
	newer.Print = func() (int, bool) { prints++; return 0, false }
	if _, ok := FinishLabel(newer, current); ok || prints != 3 {
		t.Fatal("普通失败不能自动再试一次")
	}
}
