package learn

import (
	"testing"
)

func Test378File(t *testing.T) {
	for file, want := range map[string]string{"stock": "/shop", "../docs/a": "/docs", "/docs/order": "/docs", "../docs-old/order": "", "part/../docs/a": "", "../private/x": ""} {
		got, ok := GrantedFile("/shop", file, []string{"/docs"})
		if got != want || ok != (want != "") {
			t.Error(file, got)
		}
	}
}
