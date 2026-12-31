package projection

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestDeep204Timer(t *testing.T) {
	dir := t.TempDir()
	v := lesson(t)
	synctest.Test(t, func(t *testing.T) {
		c, e := Open(dir, units(), Config{Every: 3, Interval: time.Second})
		if e != nil {
			t.Fatal(e)
		}
		defer c.Close()
		stream, e := c.Track(v.Header, nil)
		if e != nil {
			t.Fatal(e)
		}
		is := func(seq int) {
			t.Helper()
			snap := c.View(v.Header)
			if snap == nil || snap.AsOfSeq != seq {
				t.Fatal("预计已写到", seq)
			}
		}
		stream.Observe(v.Events[0])
		time.Sleep(600 * time.Millisecond)
		stream.Observe(v.Events[1])
		is(-1)
		time.Sleep(410 * time.Millisecond)
		synctest.Wait()
		is(1)
		stream.Observe(v.Events[2])
		stream.Observe(v.Events[3])
		is(1)
		stream.Observe(Event{Seq: 4, Type: "step/start"})
		is(4)
		stream.Observe(Event{Seq: 5, Type: "turn/end"})
		is(5)
		stream.Observe(Event{Seq: 7, Type: "turn/end"})
		is(5)
		if stream.Close() != ErrGap {
			t.Fatal("缺号不能接写")
		}
	})
}
