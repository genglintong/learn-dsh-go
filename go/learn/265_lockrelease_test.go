package learn

import (
	"sync"
	"sync/atomic"
	"testing"
)

func Test265Ticket(t *testing.T) {
	var calls atomic.Int32
	old := ReleaseTicket(func() { calls.Add(1) })
	var group sync.WaitGroup
	for range 12 {
		group.Go(old)
	}
	group.Wait()
	old()
	if calls.Load() != 1 {
		t.Fatal("同一次获取只能释放一次")
	}
	fresh := ReleaseTicket(func() { calls.Add(1) })
	fresh()
	if calls.Load() != 2 {
		t.Fatal("新获取必须有自己的释放机会")
	}
}
