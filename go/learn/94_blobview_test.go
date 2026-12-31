package learn

import (
	"encoding/json"
	"strings"
	"testing"
)

func Test94ViewIsACopy(t *testing.T) {
	item := map[string]any{"text": "price=7", "other": map[string]any{"blob": "AAECAw=="}}
	doc := map[string]any{"contents": []any{item}}
	rendered, _ := json.Marshal(ResourceView(doc))
	if !strings.Contains(string(rendered), "price=7") || !strings.Contains(string(rendered), "8 base64 characters") || strings.Contains(string(rendered), "AAECAw==") {
		t.Fatal("missing text or exposed binary")
	}
	if item["other"].(map[string]any)["blob"] != "AAECAw==" {
		t.Fatal("the projection overwrote the caller's value")
	}
}
