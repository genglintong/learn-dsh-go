package account

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestDeep229Revoke(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth-api/v0/users/logout" || r.Method != "POST" || r.Header.Get(Header) == "" {
			t.Error("请求边界")
		}
		if calls.Add(1) != 2 {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"biz_code":0,"biz_data":{}}}`))
	}))
	defer server.Close()
	limit := 2
	s, e := Open(Config{PlatformOrigin: server.URL, AllowLoopbackHTTP: true, LogoutRetryDelay: time.Millisecond, LogoutMaxRetries: &limit})
	if e != nil {
		t.Fatal("open")
	}
	defer s.Close()
	s.revoke(Client{}, randomString())
	if calls.Load() != 2 {
		t.Fatal("成功后停止重试")
	}
	s.revoke(Client{}, randomString())
	if calls.Load() != 5 {
		t.Fatal("拒绝时共尝试三次")
	}
	s.Close()
	s.revoke(Client{}, randomString())
	if calls.Load() != 5 {
		t.Fatal("宿主关闭不能继续请求")
	}
}
