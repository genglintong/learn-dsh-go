package learn

import (
	"maps"
	"testing"
)

func Test132Environment(t *testing.T) {
	env := map[string]string{"PS1": "$", "PROMPT_COMMAND": "old", "NO_COLOR": "0", "LANG": "C"}
	if got := PowerEnv(env); !maps.Equal(got, map[string]string{"NO_COLOR": "1", "LANG": "C"}) {
		t.Fatal(got)
	}
	if env["NO_COLOR"] != "0" || env["PS1"] != "$" {
		t.Fatal("source env mutated")
	}
	if PowerEnv(nil)["NO_COLOR"] != "1" {
		t.Fatal("missing default")
	}
}
