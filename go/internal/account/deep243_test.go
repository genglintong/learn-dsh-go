package account

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeep243Prepare(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Error("unexpected path")
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"later","client_requirements":{"deepseek-harness":{"min_version":"8.0.0"}}}]}`))
	}))
	defer s.Close()
	cfg, _ := ParseProvider(nil)
	key := randomString()
	p, e := EnvironmentProvider(cfg, func(k string) string {
		if k == "DSH_ACCOUNT_BASE_URL" {
			return s.URL + "/anthropic"
		}
		return key
	})
	if e != nil {
		t.Fatal("host setup")
	}
	defer p.Close()
	target := p.BaseURL() + "/v1/messages"
	if a, _, why := p.Prepare(t.Context(), "later", target); a != nil || why != "CLIENT_UPGRADE_REQUIRED" {
		t.Fatal("拒绝表")
	}
	if a, _, why := p.Prepare(t.Context(), "outside", "https://outside.invalid"); a != nil || why != SignInRequired {
		t.Fatal("目标地址越界")
	}
	a, m, why := p.Prepare(t.Context(), "deepseek-flash", target)
	if a == nil || m.SystemPromptUpdate != "in-history" || why != "" || a.Headers[Header] != key {
		t.Fatal("未列出的内建模型仍可解析")
	}
	if a.Reject() != nil {
		t.Fatal("reject")
	}
	if a, _, why := p.Prepare(t.Context(), "deepseek-flash", target); a != nil || why != SignInRequired {
		t.Fatal("下一次必须重新取授权")
	}
}
