package learn

import (
	"testing"
)

func Test209Resolve(t *testing.T) {
	for _, c := range []struct {
		input []string
		want  string
	}{
		{[]string{"absent", "account"}, "account"}, {[]string{"invalid", "account"}, "blocked"}, {[]string{"unresolved", "account"}, "blocked"}, {[]string{"api-key", "invalid"}, "api-key"}, {nil, "missing"}} {
		if got := ResolveChoice(c.input); got != c.want {
			t.Fatal(c, got)
		}
	}
}
