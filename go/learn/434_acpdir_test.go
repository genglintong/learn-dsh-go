package learn

import (
	"path/filepath"
	"testing"
)

func Test434MatchCounter(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "desk"), filepath.Join(root, "alias")
	if !MatchCounter(a, b, map[string]string{a: a, b: a}) {
		t.Fatal("两个入口指向同一目录")
	}
	if MatchCounter(a, b, map[string]string{b: a}) {
		t.Fatal("不能混用解析结果和原始路径")
	}
	if MatchCounter(a, b, map[string]string{a: a, b: b}) {
		t.Fatal("不能跨工作区恢复")
	}
	if !MatchCounter(a, a+string(filepath.Separator)+".", nil) {
		t.Fatal("缺失时应回退到两边原路径")
	}
	if MatchCounter("", "", nil) || MatchCounter("local", "local", nil) {
		t.Fatal("缺少绝对路径")
	}
}
