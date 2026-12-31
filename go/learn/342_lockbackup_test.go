package learn

import (
	"testing"
)

func Test342Restore(t *testing.T) {
	a, b, empty := "saved", "dirty", ""
	for _, q := range []struct {
		before, after *string
		want          string
	}{{nil, &empty, "删除新增文件"}, {&empty, nil, "写回原文"}, {nil, nil, "保持"}, {&a, &a, "保持"}, {&a, &b, "写回原文"}} {
		if RestoreAction(q.before, q.after) != q.want {
			t.Fatal(q.want)
		}
	}
}
