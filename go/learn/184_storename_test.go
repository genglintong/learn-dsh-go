package learn

import (
	"testing"
)

func Test184Names(t *testing.T) {
	for _, name := range []string{"a", "basket_2", "session_projcache"} {
		if !DomainNameOK(name) {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"", "_prices", "2_items", "A", "item.x", "../other", "abc/", "表名", "a-b"} {
		if DomainNameOK(name) {
			t.Fatal(name)
		}
	}
}
