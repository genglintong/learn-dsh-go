package atomicwrite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestDeep265Acquire(t *testing.T) {
	target := filepath.Join(t.TempDir(), "profile", "package.json")
	unlock, err := Acquire(t.Context(), target)
	if err != nil {
		t.Fatal("无法首次获取")
	}
	defer unlock()
	raw, err := os.ReadFile(target + ".lock")
	if err != nil || string(raw) != strconv.Itoa(os.Getpid())+"\n" {
		t.Fatal("缺少兼容的锁文件")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = Acquire(ctx, target); !errors.Is(err, context.Canceled) {
		t.Fatal("取消后不应等待")
	}
	unlock()
	second, err := Acquire(t.Context(), target)
	if err != nil {
		t.Fatal("上次未释放")
	}
	defer second()
	unlock()
	if _, err = os.Stat(target + ".lock"); err != nil {
		t.Fatal("后继锁被删")
	}
}
