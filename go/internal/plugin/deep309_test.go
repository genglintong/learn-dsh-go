package plugin

import (
	"testing"
)

func TestDeep309Kinds(t *testing.T) {
	for _, v := range fixture(t).Specs {
		got, e := ParseInstallSpec(" " + v.Spec + " ")
		must(t, e)
		same(t, got, v)
	}
	for _, v := range []string{"@shop/stock@", "file:./here", "../stock", "@Bad/stock"} {
		_, e := ParseInstallSpec(v)
		same(t, e, ErrSpec)
	}
}
