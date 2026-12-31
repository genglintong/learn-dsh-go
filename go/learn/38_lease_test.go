package learn

import (
	"errors"
	"testing"
)

func Test38CompetingWriters(t *testing.T) {
	busy, invalid := errors.New("held"), errors.New("bad journal")
	held, releases, repairs := false, 0, 0
	acquire := func() (func(), error) {
		if held {
			return nil, busy
		}
		held = true
		return func() { held = false; releases++ }, nil
	}
	repair := func() error { repairs++; return nil }
	err := WithOwnership(acquire, func() error {
		if !held {
			t.Error("没有取得写权就开始修复")
		}
		if e := WithOwnership(acquire, repair); !errors.Is(e, busy) {
			t.Error("第二位写者不能进入")
		}
		if !held {
			t.Error("竞争者释放了其他进程的锁")
		}
		repairs++
		return invalid
	})
	if !errors.Is(err, invalid) || held || releases != 1 || repairs != 1 {
		t.Fatalf("失败后仍需归还写权。已释放 %d 次，已修复 %d 次", releases, repairs)
	}
	if err = WithOwnership(acquire, repair); err != nil || held || repairs != 2 || releases != 2 {
		t.Fatal("下一位合法写者必须能接手")
	}
}
