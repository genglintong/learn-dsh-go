package main

import (
	"dsh-lesson/internal/account"
	"dsh-lesson/internal/discovery"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// modelLab needs no model service. Only the synthetic account directory
// makes HTTP requests, and only to the local in-process server.
func modelLab(t *testing.T) *sdkRuntime {
	t.Helper()
	dir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/models" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"shop","api_capabilities":{"anthropic_messages":{}},"client_requirements":{"deepseek-harness":{"min_version":"0.1.0"}},"context_window":262144,"max_output_tokens":2048}]}`)
	}))
	t.Cleanup(server.Close)
	t.Setenv("DSH_HOME", dir)
	t.Setenv("DSH_CONTEXT_WINDOW", "262144")
	t.Setenv("DEEPSEEK_API_KEY", "synthetic-fixture")
	t.Setenv("DSH_ACCOUNT_ACCESS_TOKEN", "synthetic-fixture")
	t.Setenv("DEEPSEEK_BASE_URL", server.URL+"/anthropic")
	t.Setenv("DSH_ACCOUNT_BASE_URL", server.URL+"/anthropic")
	h, err := openModelHost(t.Context(), dir)
	if err != nil {
		t.Fatal("无法打开临时配置")
	}
	t.Cleanup(h.close)
	h.implicit = true
	api, err := discovery.ParseOfficial(map[string]any{"thinking": "disabled", "models": []map[string]string{{"id": "shop"}, {"id": "tea"}}})
	if err != nil {
		t.Fatal("测试目录无效")
	}
	acct, err := account.ParseProvider(map[string]any{"reasoningEffort": "low"})
	if err != nil {
		t.Fatal("账户目录无效")
	}
	r := &sdkRuntime{ctx: t.Context(), provider: discovery.OfficialProvider, model: "shop", host: h, deepSeek: sdkDeepSeekConfig{options: api}, accountConfig: &acct}
	r.app.Journal.Root = dir
	if r.openOfficial(&sdkRequestContext{Model: r.model}) != nil {
		t.Fatal("无法构造 API 目录")
	}
	t.Cleanup(r.official.Close)
	r.app.Model, err = r.messagesModel(r.provider, r.model)
	if err != nil {
		t.Fatal("无法构造 API 模型")
	}
	return r
}
