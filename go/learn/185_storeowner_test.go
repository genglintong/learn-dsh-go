package learn

import (
	"errors"
	"testing"
)

func Test185Acquire(t *testing.T) {
	held := map[string]bool{}
	calls := 0
	ready := func() error { calls++; return nil }
	bad := func() error {
		if !held["basket"] {
			t.Fatal("读盘前尚未占名")
		}
		if ClaimDomain(held, "basket", ready) {
			t.Fatal("重复打开")
		}
		return errors.New("格式错误")
	}
	if ClaimDomain(held, "basket", bad) || held["basket"] || calls != 0 {
		t.Fatal("失败后没有归还")
	}
	if !ClaimDomain(held, "basket", ready) || !held["basket"] || calls != 1 {
		t.Fatal("重开失败")
	}
	if ClaimDomain(held, "basket", ready) || calls != 1 {
		t.Fatal("已有句柄重复打开")
	}
}
