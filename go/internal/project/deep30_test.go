package project

import (
	"errors"
	"strings"
	"testing"
)

func TestDeep30Match(t *testing.T) {
	lines := []string{"  x  ", "x   ", "  x", "x", "“T”\u00a0—", "x  "}
	check := func(start int, eof bool, want int, p ...string) {
		t.Helper()
		if got := seek(lines, p, start, eof); got != want {
			t.Errorf("从 %d 查找 %q，末尾=%t，希望 %d，实际 %d", start, p, eof, want, got)
		}
	}
	check(0, false, 3, "x")
	check(4, false, 5, "x")
	check(0, false, 4, "\"T\" -")
	check(0, true, 5, "x")
	check(0, true, -1, "“T”\u00a0—")
	check(0, false, 1, "x", "  x")
	check(0, false, 0, "x", "x", "x")
	check(2, false, 2)
	check(4, false, -1, "x", "y")
}

func TestPatchGrammarAndOutput(t *testing.T) {
	for _, tc := range []struct{ before, body, want string }{
		{"a\nb\n", "@@\n-a\n+A\n@@\n-b\n+B", "A\nB\n"},
		{"once", "-once", ""},
		{"a\nb\n", "@@\n+a\n@@\n+b", "a\nb\na\nb\n"},
		{"a\n\n", "@@\n+after", "a\nafter\n"},
		{"z\n  x  \nx\n", "@@ z\n-x\n+\n+result", "z\n  x  \n\nresult\n"},
		{"hello", "@@\n-hello\n+bye\n ", "bye\n"},
		{"old\nold\n", "@@\n-old\n+end\n*** End of File", "old\nend\n"},
	} {
		ops, err := parsePatch("<<\"EOF\"\n*** Begin Patch\n*** Update File: main.txt\n" + tc.body + "\n*** End Patch\nEOF")
		if err != nil || len(ops) != 1 || ops[0].line != 3 {
			t.Fatalf("解析失败，%v", err)
		}
		got, err := applyHunks(tc.before, ops[0].hunks, "test")
		if err != nil || got != tc.want {
			t.Fatalf("期望 %q，得到 %q，%v", tc.want, got, err)
		}
	}
	// A second hunk cannot match the newly produced first line.
	ops, _ := parsePatch("*** Begin Patch\n*** Update File: a\n-a\n+b\n@@\n-b\n+c\n*** End Patch")
	got, err := applyHunks("a\n", ops[0].hunks, "test")
	var problem filesystemError
	if got != "" || !errors.As(err, &problem) || problem.code != "FS_PATCH_MISMATCH" || !strings.Contains(problem.message, "line 5 (oldLines)") {
		t.Fatal("不应该返回局部结果")
	}
}

func TestPatchSyntax(t *testing.T) {
	for _, tc := range []struct {
		body string
		line string
	}{
		{"*** Update File: z", "2"},
		{"*** Update File: z\n@@\n@@", "4"},
		{"*** Update File: z\n@@\n*** End of File", "4"},
		{"*** Update File: z\n-z\n*** End of File\n+oops", "5"},
		{"*** Update File: z\n*x", "3"},
		{"*** Environment ID: xyz", "2"},
		{"*** Delete File: x\n+false", "3"},
		{"*** End Patch\n+after", "3"},
		{"*** Add File: x\nwrong", "3"},
	} {
		_, err := parsePatch("*** Begin Patch\n" + tc.body + "\n*** End Patch")
		if err == nil || !strings.Contains(err.Error(), "line "+tc.line+":") {
			t.Errorf("%q 错误行号 %v", tc.body, err)
		}
	}
}
