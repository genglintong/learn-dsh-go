package discovery

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestDeep241Generation(t *testing.T) {
	// The loader intentionally ignores cancellation until the test releases it.
	release := make(chan struct{})
	c := NewCache(Dependencies{Load: func(_ context.Context, _ string, h Headers) (*Listing, error) {
		if h["v"] == "A" {
			<-release
		}
		return cached(h["v"]), nil
	}})
	defer c.Close()
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	settings := Settings{URL: "https://shop.invalid/models", Timeout: time.Second}
	c.mu.Lock()
	old := c.startLocked(settings, Headers{"v": "A"})
	c.invalidateLocked()
	next := c.startLocked(settings, Headers{"v": "B"})
	c.mu.Unlock()
	select {
	case <-next.done:
	case <-time.After(2 * time.Second):
		t.Fatal("新请求阻塞")
	}
	unblock()
	select {
	case <-old.done:
	case <-time.After(2 * time.Second):
		t.Fatal("过期请求没有结束")
	}
	v := c.Current()
	if v.Listing == nil || v.Listing.Entries[0].ID != "B" {
		t.Fatal("过期结果不能替换新目录")
	}
}
