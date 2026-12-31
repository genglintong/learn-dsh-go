package learn

import "testing"

func Test429SecondLook(t *testing.T) {
	for _, ex := range []struct {
		before, after, allow bool
		want                 string
		prints               int
	}{
		{true, true, true, "printed", 1}, {true, false, true, "UNKNOWN_TOOL", 0},
		{false, true, true, "UNKNOWN_TOOL", 0}, {false, false, false, "HOOK_DENIED", 0},
		{true, true, false, "HOOK_DENIED", 0},
	} {
		current, checks, prints := ex.before, 0, 0
		got := CheckTwice(func() bool { return current }, func() bool { checks++; current = ex.after; return ex.allow }, func() { prints++ })
		if got != ex.want || prints != ex.prints || checks != 1 {
			t.Fatalf("%+v 得到 %s，审批 %d 次，打印 %d 次", ex, got, checks, prints)
		}
	}
	if CheckTwice(nil, nil, func() { t.Fatal("未声明的回调") }) != "UNKNOWN_TOOL" {
		t.Fatal("无定义时不能放行")
	}
}
