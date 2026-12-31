package profile

import (
	"testing"
	"time"
)

func TestDeep269Queue(t *testing.T) {
	editor := start(t, setup(t))
	block := &blockingEditor{Editor: editor, entered: make(chan struct{}), release: make(chan struct{})}
	owner := NewDefault(block, DefaultID, initial)
	first := owner.Enqueue(t.Context(), Selection{Provider: "sample", Model: "first"})
	select {
	case <-block.entered:
	case <-first:
		t.Fatal("第一次保存没有进入编辑器")
		return
	case <-time.After(2 * time.Second):
		t.Fatal("第一次保存未到达")
		return
	}
	second := owner.Enqueue(t.Context(), next)
	select {
	case <-second:
		close(block.release)
		t.Fatal("第二次写入越过了阻塞中的第一次保存")
	default:
	}
	close(block.release)
	if <-first != ErrIO || <-second != nil || owner.CurrentSelection() != next {
		t.Fatal("失败只归属于自己的票号")
	}
}
