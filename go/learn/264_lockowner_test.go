package learn

import (
	"testing"
)

func Test264Owner(t *testing.T) {
	calls := 0
	gone := func(pid int) bool { calls++; return pid == 31 }
	for _, s := range []string{"", "\n", "31", "0\n", "15\n", "+31\n", "31\n\n", "2147483648\n", "3 1\n"} {
		if ExpiredOwner(s, 15, gone) {
			t.Fatal("损坏或本进程记录不能接管")
		}
	}
	if calls != 0 {
		t.Fatal("应先校验记录再询问系统")
	}
	if !ExpiredOwner("31\n", 15, gone) || ExpiredOwner("22\n", 15, gone) {
		t.Fatal("只有确认退出才过期")
	}
}
