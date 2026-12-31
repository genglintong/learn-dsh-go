package ptc

import (
	"context"
	"strings"
	"testing"
)

func TestDeep162Owner(t *testing.T) {
	c := Default()
	c.PerMinute = 1
	c.TimeoutMS = 30000
	owner := new(Owner)
	defer owner.Close()
	run := func(code string) string {
		return owner.Run(t.Context(), c, []string{"read"}, map[string]any{"code": code, "description": "test"}, func(context.Context, []Call) ([]Reply, error) { t.Fatal("over budget"); return nil, nil }).Text
	}
	if !strings.Contains(run("const n=7;await tools.read({})"), "limit of 0") {
		t.Fatal("quota")
	}
	if got := run("inspect(n)"); got != "7\n" {
		t.Fatal("lost on refusal", got)
	}
	owner.Close()
	if got := run("inspect(typeof n)"); got != "undefined\n" {
		t.Fatal("survived close", got)
	}
}
