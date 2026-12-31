package account

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeep244Picker(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"deepseek-flash","name":"Store","api_capabilities":{"anthropic_messages":{}}},{"id":"not-offered"}]}`))
	}))
	defer s.Close()
	cfg, _ := ParseProvider(map[string]any{"maxTokens": 4321, "modelOverrides": map[string]any{"deepseek-flash": map[string]any{"contextWindow": 8000}}})
	value := randomString()
	open := func() *Provider {
		p, e := EnvironmentProvider(cfg, func(k string) string {
			if k == "DSH_ACCOUNT_BASE_URL" {
				return s.URL + "/anthropic"
			}
			return value
		})
		if e != nil {
			t.Fatal("provider")
		}
		t.Cleanup(p.Close)
		return p
	}
	rows, e := open().Directory(t.Context())
	if e != nil || len(rows) != 1 || rows[0]["name"] != "Store" || rows[0]["provider"] != ProviderName || rows[0]["defaultMaxTokens"] != int64(4321) {
		t.Fatal("选择器只显示可选模型")
	}
	ctx, ok := rows[0]["context"].(map[string]int64)
	if !ok || ctx["contextWindow"] != 8000 {
		t.Fatal("窗口覆盖丢失")
	}
	raw, _ := json.Marshal(rows)
	if bytes.Contains(raw, []byte(value)) || bytes.Contains(raw, []byte(s.URL)) {
		t.Fatal("暴露了内部部署信息")
	}
	value = ""
	rows, e = open().Directory(t.Context())
	if e != nil || rows == nil || len(rows) != 0 {
		t.Fatal("退出后应给前端空数组")
	}
}
