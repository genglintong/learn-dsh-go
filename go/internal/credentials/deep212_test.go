package credentials

import (
	"testing"
)

func TestDeep212Commit(t *testing.T) {
	svc := NewService(NewStore())
	var previous *Attempt
	stop := register(t, svc, func(a *Attempt) error {
		if previous != nil && previous.Commit(grant(1)) == nil {
			return ErrFlow
		}
		previous = a
		if err := a.Commit(grant(2)); err != nil {
			return err
		}
		svc.Cancel(basket)
		if a.Context().Err() != nil {
			return ErrFlow
		}
		return nil
	})
	defer stop()
	for range 2 {
		state, err := svc.Begin(t.Context(), basket, "", Interaction{})
		if err != nil || state != Authorized {
			t.Fatal("旧实例不能写，提交阶段不能取消")
		}
	}
	if previous.Commit(grant(3)) == nil {
		t.Fatal("已离开的申请不能补写")
	}
}
