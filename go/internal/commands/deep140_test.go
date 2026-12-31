package commands

import (
	"reflect"
	"testing"
)

func TestDeep140Run(t *testing.T) {
	r := New(map[string]bool{"goal": true, "feedback": true})
	for _, line := range []string{"/goal", "/goal \t42 ", "/feedback price"} {
		cmd, ok := r.Raw("x", line)
		if !ok {
			t.Fatal(line)
		}
		run := cmd.RunData("a")
		if run["commandId"] != "a" || run["name"] != cmd.Name || !reflect.DeepEqual(run["source"], map[string]string{"kind": "user"}) {
			t.Fatal(run)
		}
		args, logged := run["args"]
		if logged == cmd.HideInput || logged && args != cmd.Args {
			t.Fatal(line, run)
		}
	}
}
