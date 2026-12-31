package workflow

import (
	"testing"
)

func TestDeep167Clip(t *testing.T) {
	body := "价🍐7"
	if got := clip(body, 4); got != body {
		t.Fatal(got)
	}
	if got := clip(body, 3); got != "价🍐\n… [truncated: 1 more characters]" {
		t.Fatal(got)
	}
	if got := clip("abcdef", 2); got != "ab\n… [truncated: 4 more characters]" {
		t.Fatal(got)
	}
}
