package main

import (
	"dsh-lesson/harness"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep38WriterOwnership(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, nativeSessionLog)
	open := func() (*sdkTimeline, error) { return openNativeSDKTimeline(root, path, "lead", false) }
	if h, err := open(); err == nil {
		h.close()
		t.Fatal("没有建档不能当成恢复")
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	first, err := open()
	if err != nil {
		t.Fatal("上次打开失败时没有释放锁", err)
	}
	defer func() {
		if first != nil {
			_ = first.close()
		}
	}()
	for i := 0; i < 2; i++ {
		other, err := open()
		if other != nil {
			other.close()
		}
		if !errors.Is(err, harness.Code("session_already_open")) {
			t.Fatal("别的写者仍持有锁，不能进入", err)
		}
	}
	if err := first.close(); err != nil {
		t.Fatal(err)
	}
	first = nil
	next, err := open()
	if err != nil {
		t.Fatal("原写者退出后应能直接接手", err)
	}
	if err := next.close(); err != nil {
		t.Fatal(err)
	}
}
