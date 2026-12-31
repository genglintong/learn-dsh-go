package account

import (
	"testing"
	"time"
)

func TestDeep242Config(t *testing.T) {
	c, e := ParseProvider(map[string]any{"modelsTimeoutMs": 2.5, "modelsMaxAgeMs": 0, "maxTokens": 1234})
	if e != nil || c.Timeout != 2500*time.Microsecond || c.MaxAge != 0 || c.MaxTokens != 1234 || c.FileQuotaCleanupBatch != 100 {
		t.Fatal("覆盖时限，保留缺省值")
	}
	for k, v := range map[string]any{"models": nil, "baseURL": "https://shop.invalid", "modelsMaxAgeMs": -1, "modelsTimeoutMs": 0, "maxTokens": .5, "fileQuotaCleanupBatch": 1001, "modelOverrides": map[string]any{"shop": map[string]any{"id": "x"}}} {
		if _, e := ParseProvider(map[string]any{k: v}); e == nil {
			t.Fatal("无效字段", k)
		}
	}
}
