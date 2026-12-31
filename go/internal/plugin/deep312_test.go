package plugin

import (
	"testing"
)

func TestDeep312Compare(t *testing.T) {
	a, e := NormalizeRegistry("HTTPS://STORE.example.org:443/v2")
	must(t, e)
	b, e := NormalizeRegistry(a)
	must(t, e)
	same(t, b, "https://store.example.org/v2/")
	same(t, a, b)
	for _, v := range []string{"file:///v2", "/parts", "https://store.example.org/?v=2", "https://store.example.org/#here"} {
		_, e = NormalizeRegistry(v)
		same(t, e, ErrRegistry)
	}
}
