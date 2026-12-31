package plugin

import (
	"testing"
)

func TestDeep340Suffix(t *testing.T) {
	b := tailBuffer{limit: 4}
	for _, step := range []struct {
		in, want string
		cut      bool
	}{{"ab", "ab", false}, {"cd", "abcd", false}, {"e", "bcde", true}, {"XYZ!1", "YZ!1", true}, {"", "YZ!1", true}} {
		b.add([]byte(step.in))
		same(t, string(b.data), step.want)
		same(t, b.truncated, step.cut)
	}
}
