package learn

import (
	"dsh-lesson/harness"
	"errors"
	"strings"
	"testing"
)

func Test14Edit(t *testing.T) {
	w := harness.NewWorkbench()
	original, _ := w.Source("price.go")
	for _, tc := range []struct {
		path, old string
		code      harness.Code
	}{
		{"price.go", "int", "ambiguous_match"}, {"price.go", "q - 7", "no_match"}, {"../price.go", "q + 7", "invalid_arguments"},
	} {
		err := Patch(w, tc.path, tc.old, "q * 7")
		if !errors.Is(err, tc.code) {
			t.Fatalf("期望 %s，得到 %v", tc.code, err)
		}
		if got, _ := w.Source("price.go"); got != original {
			t.Fatal("失败却改变了源码")
		}
	}
	if err := Patch(w, "price.go", "q + 7", "q * 7"); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.Source("price.go"); got != strings.Replace(original, "q + 7", "q * 7", 1) {
		t.Fatal("只允许唯一匹配的局部变更")
	}
	t.Log("多处匹配、找不到和越界路径保持原文 → 唯一匹配才替换")
}
