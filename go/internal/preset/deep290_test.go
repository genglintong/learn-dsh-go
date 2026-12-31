package preset

import (
	"strings"
	"testing"
)

func TestDeep290Shape(t *testing.T) {
	leaf := Fields{"name": "shelf", "config": 42}
	group := Fields{"name": "group", "group": true, "config": []any{leaf, Fields{}}}
	if problemAt([]any{leaf}, "") != "" {
		t.Fatal("普通插件的参数由工厂解释")
	}
	if !strings.HasPrefix(problemAt([]any{leaf, group}, ""), "row 2 row 2 ") {
		t.Fatal("需要完整行号")
	}
	group["config"] = false
	if !strings.HasPrefix(problemAt([]any{group}, ""), "group row 1 ") {
		t.Fatal("组只能接受列表")
	}
}
