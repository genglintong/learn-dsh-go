package learn

import (
	"slices"
	"testing"
)

func Test269Save(t *testing.T) {
	var attempted []string
	order := []string{"a", "b", "c"}
	results, saved := QueueSave(order, func(id string) bool { attempted = append(attempted, id); return id == "b" })
	if !saved || !slices.Equal(results, []bool{false, true, false}) || !slices.Equal(attempted, order) {
		t.Fatal("拒绝一次不应取消后续请求")
	}
	if _, ok := QueueSave(nil, nil); ok {
		t.Fatal("空队列没有成功写入")
	}
}
