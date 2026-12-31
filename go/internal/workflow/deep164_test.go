package workflow

import (
	"strings"
	"testing"
)

func TestDeep164Fields(t *testing.T) {
	phase := Schema{"title": "pay"}
	value := Schema{"script": "return 42", "meta": Schema{"name": "", "description": "sum", "phases": []any{phase}}}
	if err := inputIssues(value); err != "" {
		t.Fatal(err)
	}
	phase["title"] = false
	value["run_in_background"] = "yes"
	value["args"] = []any{}
	err := inputIssues(value)
	for _, key := range []string{"meta.phases[0].title", "run_in_background", "args"} {
		if !strings.Contains(err, key) {
			t.Fatal(key, err)
		}
	}
	if err := inputIssues(Schema{}); !strings.Contains(err, "meta") || !strings.Contains(err, "script") {
		t.Fatal(err)
	}
}
