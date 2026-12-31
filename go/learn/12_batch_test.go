package learn

import (
	"context"
	"slices"
	"testing"
	"time"
)

func Test12Batch(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	// A cannot finish until C starts. With two slots, B must free a slot
	// without waiting for the earlier result A to be published.
	startedC := make(chan struct{})
	out, err := ReadBatch(ctx, func(ctx context.Context, id string) string {
		switch id {
		case "A":
			select {
			case <-startedC:
			case <-ctx.Done():
				return "blocked"
			}
		case "C":
			close(startedC)
		}
		return id
	})
	if err != nil {
		t.Fatalf("A 等 C，检查并发声明与槽位数：%v", err)
	}
	var order []string
	for _, e := range out.Events {
		if e.Type == "tool.result" {
			order = append(order, e.CallID)
		}
	}
	if out.Text != "ABC" || !slices.Equal(order, []string{"A", "B", "C"}) {
		t.Fatalf("结算顺序 %v，期望 A B C", order)
	}
	t.Log("B 先释放槽位 → C 开始 → A 可以结束 → 按 A、B、C 发布")
}
