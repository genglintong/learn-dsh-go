package learn

import "testing"

func Test30StrongestMatch(t *testing.T) {
	for _, tc := range []struct {
		lines []string
		start int
		eof   bool
		want  int
	}{
		{[]string{"x  ", "x"}, 0, false, 1},
		{[]string{"  x", "x "}, 0, false, 1},
		{[]string{"  x ", "other"}, 0, false, 0},
		{[]string{"x", "x"}, 1, false, 1},
		{[]string{"x", "other"}, 0, true, -1},
		{[]string{"x", " x "}, 0, true, 1},
		{nil, 0, false, -1},
	} {
		if got := FindLine(tc.lines, "x", tc.start, tc.eof); got != tc.want {
			t.Fatalf("输入 %q，起点 %d，末尾 %t，希望下标 %d，得到 %d", tc.lines, tc.start, tc.eof, tc.want, got)
		}
	}
}
