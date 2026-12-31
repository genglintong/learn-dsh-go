package plugin

import (
	"testing"
)

func TestDeep329Pair(t *testing.T) {
	f := compatInput(t)
	for _, s := range f.Stable {
		same(t, ValidExemption(s, RuntimeVersion), true)
	}
	for _, s := range f.InvalidKeys {
		same(t, ValidExemption(s, RuntimeVersion), false)
	}
	for _, v := range []string{"^1", "v1.2.3", "1.0", "1.0.0 "} {
		same(t, ValidExemption("stock@1.0.0", v), false)
	}
}
