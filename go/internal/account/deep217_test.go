package account

import (
	"testing"
)

func TestDeep217Cookies(t *testing.T) {
	got := mergeCookies("size=M; tone=red; unknown", "tone = blue; style=a=b; size=L; =x")
	if got != "size=L; tone=blue; style=a=b" {
		t.Fatal("不能丢掉值里的等号或改变覆盖顺序")
	}
	if mergeCookies("x=1; y=2", "") != "x=1; y=2" {
		t.Fatal("空覆盖层应保留原值")
	}
}
