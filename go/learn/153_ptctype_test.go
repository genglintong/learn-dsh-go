package learn

import (
	"testing"
)

func Test153Binding(t *testing.T) {
	for _, tc := range []struct {
		k    string
		must bool
		want string
	}{{"integer", false, "p?: number"}, {"string", true, "p: string"}, {"boolean", false, "p?: boolean"}, {"custom", true, "p: JsonValue"}} {
		if got := BindingType("p", tc.k, tc.must); got != tc.want {
			t.Fatal(got)
		}
	}
}
