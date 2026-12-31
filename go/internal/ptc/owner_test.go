package ptc

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestScopedPrograms(t *testing.T) {
	c := Default()
	o := new(Owner)
	defer o.Close()
	dispatch := func(ctx context.Context, list []Call) ([]Reply, error) {
		if len(list) != 2 || list[1].ID != 2 || list[0].Name != "read" {
			t.Fatal("incorrect call order")
		}
		return []Reply{{ID: 1, Value: map[string]any{"n": 7}, Display: "unit"}, {ID: 2, Value: map[string]any{"n": 6}, Display: "qty"}}, nil
	}
	for i, tc := range []struct{ input, output string }{
		{`const n:number = await Promise.resolve(7);inspect(n)`, "7\n"},
		{`inspect(n * 6)`, "42\n"},
		{`const [a,b] = await Promise.all([tools.read({}), tools.read({})]);inspect(a,b); inspect(a.n * b.n)`, "unit qty\n42\n"},
		{`inspect(typeof os,typeof std,typeof process,typeof require,typeof eval,typeof Function)`, "undefined undefined undefined undefined undefined undefined\n"},
		{`let i=0;const add=()=>++i;inspect(add())`, "1\n"},
		{`i++;inspect(i,add(),i)`, "2 2 2\n"},
		{`inspect(i,add(),i)`, "2 3 2\n"},
	} {
		out := o.Run(t.Context(), c, []string{"read"}, map[string]any{"code": tc.input, "description": "demo"}, dispatch)
		if out.Text != tc.output || out.Code != "" {
			t.Fatalf("%d %q %s", i, out.Text, out.Code)
		}
	}
}
func TestCancelProgram(t *testing.T) {
	o := new(Owner)
	defer o.Close()
	c := Default()
	run := func(body string, deadline float64) string {
		return o.Run(t.Context(), c, nil, map[string]any{"description": "demo", "code": body, "timeoutMs": deadline}, nil).Text
	}
	if got := run("const saved=7;inspect(saved)", 9000); got != "7\n" {
		t.Fatal(got)
	}
	before := time.Now()
	if got := run("while(true){}", 80); !strings.Contains(got, "timeout") || time.Since(before) > 3*time.Second {
		t.Fatal(got)
	}
	if got := run("inspect(typeof saved)", 5000); got != "undefined\n" {
		t.Fatal(got)
	}
}
func TestCompileBoundaries(t *testing.T) {
	for _, src := range []string{"return 7", "enum Price { unit };inspect(Price.unit)", "await import('node:path')", "import x from 'other';inspect(x)"} {
		if _, err := compile(src, Default(), nil); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}
