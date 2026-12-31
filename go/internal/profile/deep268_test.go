package profile

import (
	"testing"
)

func TestDeep268Fields(t *testing.T) {
	fields := next.Fields()
	fields["description"] = "extra"
	selected, err := SelectionFrom(fields)
	if err != nil || selected != next || len(selected.Fields()) != 2 {
		t.Fatal("只保留模型选择本身")
	}
	for _, k := range []string{"provider", "model", "reasoningEffort"} {
		bad := initial.Fields()
		bad[k] = ""
		if _, err := SelectionFrom(bad); err == nil {
			t.Fatal("不接受显式空值")
		}
	}
}
