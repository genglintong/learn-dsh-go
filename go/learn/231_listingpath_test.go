package learn

import (
	"testing"
)

func Test231Root(t *testing.T) {
	for input, want := range map[string]string{
		"https://shop.invalid/anthropic/v1": "https://shop.invalid/models", "http://127.0.0.1:8040/test?q=1": "http://127.0.0.1:8040/models",
		"https://shop.invalid": "https://shop.invalid/models", "/anthropic": "", "file:///x": "", "https://guest@example.invalid": ""} {
		if DirectoryURL(input) != want {
			t.Fatal("目录地址没有保留正确来源")
		}
	}
}
