package learn

import (
	"testing"
)

func Test320Queue(t *testing.T) {
	old := map[string]string{"stock": "同意", "box": "拒绝"}
	next := MergeBuildQueue(old, []string{"stock", "box", "fruit", "fruit"})
	if len(next) != 3 || next["stock"] != "同意" || next["box"] != "拒绝" || next["fruit"] != "待定" {
		t.Fatal("不能冲掉已有决定")
	}
	if len(old) != 2 {
		t.Fatal("输入表被修改")
	}
}
