package credentials

import (
	"testing"
)

func TestDeep211Owner(t *testing.T) {
	svc := NewService(NewStore())
	run := func(a *Attempt) error { return a.Commit(grant(1)) }
	first := register(t, svc, run)
	if _, ok := svc.Describe(basket); !ok {
		t.Fatal("登记后可查")
	}
	if _, e := svc.Register(Flow{Key: basket, Run: run}); e != ErrDuplicateFlow {
		t.Fatal("重复键")
	}
	first()
	second := register(t, svc, run)
	first()
	if _, ok := svc.Describe(basket); !ok {
		t.Fatal("重复释放不能拿走下一代")
	}
	second()
	if len(svc.List()) != 0 {
		t.Fatal("注销未生效")
	}
}
