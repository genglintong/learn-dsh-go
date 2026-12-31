package discovery

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestDeep240View(t *testing.T) {
	s := Settings{URL: "https://shop.invalid/models", Timeout: time.Second, MaxAge: time.Minute}
	var count atomic.Int32
	h := Headers{"mode": "shop"}
	c := NewCache(Dependencies{Credential: func(context.Context, string) (Headers, error) { return h, nil },
		Load: func(context.Context, string, Headers) (*Listing, error) { count.Add(1); return cached("A"), nil }})
	defer c.Close()
	for range 2 {
		v, e := c.View(t.Context(), s)
		if e != nil || !v.Authenticated || v.Listing == nil || v.Listing.Entries[0].ID != "A" {
			t.Fatal("首次读取应等到首个结果")
		}
		v.Listing.Entries[0].ID = "changed"
	}
	h = nil
	v, e := c.View(t.Context(), s)
	if e != nil || v.Authenticated || v.Listing != nil || count.Load() != 1 {
		t.Fatal("缓存不应外泄，注销后不能复用")
	}
	cancelled, stop := context.WithCancel(t.Context())
	stop()
	if _, e := c.View(cancelled, s); e != context.Canceled {
		t.Fatal("不要覆盖调用者的取消")
	}
}
