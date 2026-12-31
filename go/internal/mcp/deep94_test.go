package mcp

import (
	"strings"
	"testing"
)

func TestDeep94RedactNestedBlob(t *testing.T) {
	item := fields{"uri": "shop://item", "text": "<price>", "extra": fields{"blob": "AAECAw=="}}
	rows := fields{"contents": []any{item}}
	got := Render("shop", rows)
	if !strings.HasPrefix(got, "MCP server: shop\n") || !strings.Contains(got, `"text":"<price>"`) || strings.Contains(got, "AAECAw==") || !strings.Contains(got, "8 base64 characters") {
		t.Fatal("expected attributed text and byte placeholder")
	}
	if item["extra"].(fields)["blob"] != "AAECAw==" {
		t.Fatal("projection mutated its input")
	}
}
