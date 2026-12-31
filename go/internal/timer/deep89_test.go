package timer

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestDeep89Burst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var s Scope
		var both, first, deb observed[string]
		d := Debounce(&s, 10*time.Millisecond, deb.add)
		h := Throttle(&s, 10*time.Millisecond, true, first.add)
		b := Throttle(&s, 10*time.Millisecond, false, both.add)
		for _, v := range []string{"A", "B", "C"} {
			d.Send(v)
			b.Send(v)
			h.Send(v)
			time.Sleep(3 * time.Millisecond)
		}
		if len(deb.values()) != 0 || !slices.Equal(both.values(), []string{"A"}) || !slices.Equal(first.values(), both.values()) {
			t.Error("第 9 毫秒只有两个节流器各发过一次 A")
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if !slices.Equal(both.values(), []string{"A", "C"}) || len(deb.values()) != 0 {
			t.Error("第 10 毫秒节流器应当只补发最后一次 C")
		}
		time.Sleep(6 * time.Millisecond)
		synctest.Wait()
		if !slices.Equal(deb.values(), []string{"C"}) || len(first.values()) != 1 {
			t.Error("第 16 毫秒只剩防抖的 C")
		}
		b.Send("D")
		d.Send("D")
		d.Stop()
		d.Send("E")
		s.Close()
		h.Send("E")
		time.Sleep(time.Second)
		synctest.Wait()
		if len(both.values()) != 2 || len(deb.values()) != 1 || len(first.values()) != 1 {
			t.Fatal("作用域结束后不能补发")
		}
	})
}
