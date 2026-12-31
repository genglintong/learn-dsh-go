package learn

import (
	"testing"
)

func Test139Route(t *testing.T) {
	for _, name := range []string{"compact", "permission", "goal", "plan", "feedback", "export", "custom"} {
		for _, args := range []string{"", "   ", " 42 "} {
			has := args == " 42 "
			ok := name == "goal" || name == "plan" || name == "compact" && !has || name == "permission" && has
			want := "prompt"
			if ok {
				want = "command"
			}
			if got := CommandRoute(name, args); got != want {
				t.Fatal(name, args, got)
			}
		}
	}
}
