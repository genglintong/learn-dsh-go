package commands

import (
	"maps"
	"testing"
)

func TestDeep141Record(t *testing.T) {
	for _, tc := range []struct {
		body, category string
		want           map[string]string
	}{
		{"\ufeff \t", "", map[string]string{}}, {"", "other", map[string]string{"category": "other"}},
		{" \n 42 \r", "task-result", map[string]string{"text": "42", "category": "task-result"}},
		{"\u0085", "", map[string]string{"text": "\u0085"}},
	} {
		v := Feedback(tc.body, tc.category)
		if v == nil || !maps.Equal(v, tc.want) {
			t.Fatal(v)
		}
	}
	if !ValidCategory("security-privacy-permission") || ValidCategory("secret") {
		t.Fatal("invalid categories")
	}
}
