package project

import (
	"errors"
	"strings"
	"testing"
)

func TestDeep27Replace(t *testing.T) {
	for _, tc := range []struct {
		before, old, next string
		all               bool
		want, code        string
	}{
		{"a\na\n", "a", "x", false, "", "FS_AMBIGUOUS_EDIT"},
		{"a\na\n", "missing", "x", true, "", "FS_EDIT_NOT_FOUND"},
		{"aaa", "aa", "$&", false, "$&a", ""},
		{"aaaa", "aa", "$&", true, "$&$&", ""},
		{"x\ny\n", "x\r\ny", "q\r\nz", false, "q\nz\n", ""},
		{"ok\n", "ok", "", false, "\n", ""},
		{"ok", "", "a", true, "", "FS_EDIT_NOT_FOUND"},
		{strings.Repeat("x", 4097), "x", strings.Repeat("y", 4096), true, "", "FS_TOO_LARGE"},
	} {
		got, err := Replace(tc.before, tc.old, tc.next, tc.all, "file")
		var problem filesystemError
		if tc.code != "" {
			if !errors.As(err, &problem) || string(problem.code) != tc.code || got != "" {
				t.Fatalf("应在写入前拒绝 %s，实际 %v", tc.code, err)
			}
		} else if err != nil || got != tc.want {
			t.Fatalf("期望 %q，得到 %q, %v", tc.want, got, err)
		}
	}
}
func TestAppliedHunks(t *testing.T) {
	if got := Hunks("empty", "", "one\n"); len(got) != 1 || got[0].OldText != nil || got[0].NewText != "one" {
		t.Fatal("插入空行基线")
	}
	if got := Hunks("same", "x\n", "x\n"); len(got) != 0 {
		t.Fatal("未改变")
	}
	for gap, want := range map[int]int{6: 1, 7: 2, 2000: 2} {
		middle := strings.Repeat("same\n", gap)
		got := Hunks("separate", "x\n"+middle+"x\n", "y\n"+middle+"y\n")
		if len(got) != want {
			t.Fatalf("gap %d: %d", gap, len(got))
		}
	}
}

func TestSparseUnequalLengths(t *testing.T) {
	gap := strings.Repeat("keep\n", 2000)
	got := Hunks("main.go", "first\n"+gap+"last\n", "a\nb\nc\n"+gap+"changed\n")
	if len(got) != 2 || got[0].NewText != "a\nb\nc\nkeep\nkeep\nkeep" || got[1].NewText != "keep\nkeep\nkeep\nchanged" {
		t.Fatal("插入两行后仍须对齐到真正的尾部修改")
	}
	// An exceptionally line-dense source is represented as one block,
	// without allocating millions of string headers for the matcher.
	dense := strings.Repeat("\n", 500001)
	if h := Hunks("dense", "first\n"+dense+"last\n", "new\n"+dense+"tail\n"); len(h) != 1 || !strings.HasSuffix(h[0].NewText, "tail") {
		t.Fatal("超出行数预算应合并显示")
	}
}
