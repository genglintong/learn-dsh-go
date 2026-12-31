package learn

import (
	"errors"
	"sync"
	"testing"
)

func Test80OnlyOneWinner(t *testing.T) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	var saved []Ticket
	d := &SharedDesk{Current: Ticket{State: "pending", Revision: 1}, Store: func(next Ticket) error { saved = append(saved, next); return nil }}
	out := make(chan string, 2)
	for _, name := range []string{"price", "stock"} {
		wg.Go(func() { <-start; out <- d.Take(name, 1) })
	}
	close(start)
	wg.Wait()
	codes := map[string]int{}
	for range 2 {
		codes[<-out]++
	}
	t.Logf("两份回答 %v，保存 %+v", codes, saved)
	if codes["STALE"] != 1 || codes["OK"] != 1 || len(saved) != 1 || d.Current != saved[0] || saved[0].Revision != 2 {
		t.Fatal("同一版只允许一次认领和一次写入")
	}
}
func Test80FailedStore(t *testing.T) {
	initial := Ticket{State: "pending", Revision: 1}
	d := &SharedDesk{Current: initial, Store: func(Ticket) error { return errors.New("disk") }}
	if code := d.Take("price", 1); code != "UNCONFIRMED" || d.Current != initial {
		t.Fatalf("写失败后不能宣布成功，实际 %s", code)
	}
}
