package main

import (
	"strings"
	"testing"
)

func TestDeep116GroupLimit(t *testing.T) {
	root := &sdkSession{runtime: &sdkRuntime{childOptions: sdkChildOptions{limit: 2}}}
	first := &sdkSession{runtime: root.runtime, child: &sdkChild{parent: root, root: root}}
	root.mu.Lock()
	defer root.mu.Unlock()
	for _, used := range []int{0, 1, 2, 3, 1} {
		root.children.active = used
		for _, caller := range []*sdkSession{root, first} {
			issue := caller.checkChildSlotLocked()
			if used < 2 && issue != nil {
				t.Fatal("有空位时仍被拒绝")
			}
			if used >= 2 && (issue == nil || issue.Code != "ACTIVATION_LIMIT_REACHED" || !strings.Contains(issue.Text, "limit: 2")) {
				t.Fatal("要从根读取限额并返回调用者能处理的错误")
			}
		}
	}
}
