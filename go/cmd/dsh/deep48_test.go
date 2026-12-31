package main

import (
	"dsh-lesson/harness"
	"testing"
)

func TestDeep48OnlyFileTools(t *testing.T) {
	for _, tc := range []struct{ name, args, want string }{
		{"read", `{"file_path":" ui/a "}`, "ui/a"},
		{"write", `{"file_path":"ui/a","content":"ok"}`, "ui/a"},
		{"edit", `{"file_path":"ui/b"}`, "ui/b"},
		{"read", `{"file_path":42}`, ""},
		{"read", `{`, ""},
		{"apply_patch", `{"file_path":"ui/a"}`, ""},
		{"bash", `{"file_path":"ui/a"}`, ""},
	} {
		call := harness.ToolCall{Function: harness.ToolFunction{Name: tc.name, Arguments: tc.args}}
		if got := touchedInstructionPath(call); got != tc.want {
			t.Fatalf("%s 预期 %q，得到 %q", tc.name, tc.want, got)
		}
	}
}
