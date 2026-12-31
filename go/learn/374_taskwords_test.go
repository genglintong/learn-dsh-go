package learn

import (
	"testing"
)

func Test374Words(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
		ok   bool
	}{
		{nil, "-", true}, {[]string{"-"}, "-", true}, {[]string{"查", " 库存"}, "查  库存", true}, {[]string{" ", " "}, "   ", false}, {[]string{"-", "查"}, "", false},
	} {
		if got, ok := TaskWords(c.in); got != c.want || ok != c.ok {
			t.Error(got, ok)
		}
	}
}
