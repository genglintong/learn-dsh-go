package discovery

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"slices"
	"sync/atomic"
	"testing"
)

func TestOfficialDirectory(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/fixtures/official-models.json")
	var suite struct {
		Models json.RawMessage
		Cases  []struct {
			Name, Mode, Base       string
			CopyBuiltin, Reordered bool
			Models                 []Model
			Reads                  int32
			IDs                    []string
		}
	}
	if err != nil || json.Unmarshal(raw, &suite) != nil || len(suite.Cases) < 11 {
		t.Fatal("fixture")
	}
	for _, tc := range suite.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			fields := map[string]any{"maxTokens": 2048}
			if tc.CopyBuiltin || tc.Reordered {
				models := Builtin()
				if tc.Reordered {
					slices.Reverse(models)
				}
				fields["models"] = models
			} else if tc.Models != nil {
				fields["models"] = tc.Models
			}
			opts, err := ParseOfficial(fields)
			if err != nil {
				t.Fatal("options")
			}
			sample := rand.Text()
			if tc.Mode == "absent" {
				sample = ""
			}
			var reads atomic.Int32
			provider, err := NewOfficial(tc.Base, opts, sample, Dependencies{Load: func(_ context.Context, url string, h Headers) (*Listing, error) {
				reads.Add(1)
				if url != "https://api.deepseek.com/models" || sample == "" || len(h) != 1 || h["x-api-key"] != sample {
					t.Error("unexpected request")
				}
				if tc.Mode == "offline" {
					return nil, ErrStatus
				}
				return Parse(suite.Models)
			}})
			if err != nil {
				t.Fatal("provider")
			}
			defer provider.Close()
			rows, err := provider.Directory(t.Context())
			if err != nil || len(rows) != len(tc.IDs) || reads.Load() != tc.Reads {
				t.Fatalf("rows=%d reads=%d", len(rows), reads.Load())
			}
			for i, id := range tc.IDs {
				if rows[i]["id"] != id {
					t.Fatal("model order")
				}
			}
			if tc.Mode == "listed" || tc.Name == "handwritten" {
				w, m := int64(24000), int64(2048)
				if tc.Name == "handwritten" {
					w, m = 4096, 1024
				}
				first := rows[0]
				if first["context"].(map[string]int64)["contextWindow"] != w || first["defaultMaxTokens"] != m || first["systemPromptUpdate"] != "in-history" || first["toolUpdate"] != "in-history" {
					t.Fatal("policy")
				}
			}
			if tc.Mode == "listed" {
				actual, _, err := provider.Catalog(t.Context())
				if err != nil || actual.Refusal("later") != Upgrade || reads.Load() != 1 {
					t.Fatal("lost refusal or duplicate read")
				}
			}
		})
	}
}
func TestOfficialInvalid(t *testing.T) {
	for _, fields := range []map[string]any{
		{"thinking": "disabled", "reasoningEffort": "low"}, {"thinking": "auto"}, {"reasoningEffort": "medium"},
		{"defaultContextWindow": 0}, {"maxTokens": 1.5}, {"modelsMaxAgeMs": -1}, {"modelsTimeoutMs": 0},
		{"models": nil}, {"models": []any{map[string]any{"id": "y", "inputModalities": []string{}}}},
		{"models": []any{map[string]any{"id": "y", "toolUpdate": "all"}}},
		{"models": []any{map[string]any{"id": "y", "imagePixelBudget": 1}}},
		{"models": []any{map[string]any{"id": "z"}, map[string]any{"id": "z"}}},
		{"models": []any{map[string]any{"id": "x", "typo": true}}}, {"modelOverrides": map[string]any{}},
	} {
		if _, err := ParseOfficial(fields); err == nil {
			t.Fatal("invalid catalog accepted")
		}
	}
}
