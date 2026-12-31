package timer

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// A virtual clock orders deadlines, not concurrent access to user data.
type observed[T any] struct {
	mu   sync.Mutex
	data []T
}

func (o *observed[T]) add(v T)     { o.mu.Lock(); defer o.mu.Unlock(); o.data = append(o.data, v) }
func (o *observed[T]) values() []T { o.mu.Lock(); defer o.mu.Unlock(); return slices.Clone(o.data) }

func TestDeep88EndScope(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var s Scope
		defer s.Close()
		var seen observed[int]
		stop := s.Interval(5*time.Millisecond, func() { seen.add(5) })
		drop := s.Timeout(7*time.Millisecond, func() { seen.add(-1) })
		s.Timeout(6*time.Millisecond, func() { seen.add(6) })
		drop()
		drop()
		if err := s.Wait(t.Context(), 8*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Millisecond)
		synctest.Wait()
		stop()
		if !slices.Equal(seen.values(), []int{5, 6, 5}) {
			t.Errorf("一次性和周期回调顺序不正确，得到 %v", seen.values())
		}
		result := make(chan error, 1)
		go func() { result <- s.Wait(t.Context(), time.Minute) }()
		s.Timeout(3*time.Millisecond, func() { seen.add(8) })
		synctest.Wait()
		s.Close()
		s.Close()
		if !errors.Is(<-result, ErrDisposed) {
			t.Error("作用域结束应唤醒正在等待的调用者")
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(seen.values()) != 3 {
			t.Fatal("已经释放的回调仍在运行")
		}
		if got := s.Wait(t.Context(), time.Second); !errors.Is(got, ErrDisposed) {
			t.Fatal("不能在已关闭的作用域里等待")
		}
	})
}

func TestDeep88Iterator(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var s Scope
		// The starter deliberately misses the first tick. Release the live
		// ticker even when Fatal exits this virtual-clock bubble early.
		defer s.Close()
		q := s.Ticks(10 * time.Millisecond)
		time.Sleep(32 * time.Millisecond)
		first, second := q.Next(), q.Next()
		time.Sleep(7 * time.Millisecond)
		synctest.Wait()
		select {
		case <-first:
			t.Fatal("空闲的节拍不能积攒")
		default:
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		select {
		case err := <-first:
			if err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal("第 40 毫秒应当交付一次")
		}
		select {
		case <-second:
			t.Fatal("一次不能唤醒两人")
		default:
		}
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		final := q.Next()
		q.End(nil)
		if <-final != io.EOF || <-q.Next() != io.EOF {
			t.Fatal("主动关闭要终止当前和将来的读取")
		}
		another := s.Ticks(time.Second)
		pending := another.Next()
		s.Close()
		if <-pending != ErrDisposed || <-another.Next() != ErrDisposed {
			t.Fatal("作用域释放不能冒充正常终点")
		}
	})
}

func TestDeep88WaitCancellation(t *testing.T) {
	var s Scope
	defer s.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(s.Wait(ctx, time.Minute), context.Canceled) {
		t.Fatal("调用者撤销应该保留原因")
	}
}
