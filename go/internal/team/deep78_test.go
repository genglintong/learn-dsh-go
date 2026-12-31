package team

import "testing"

func TestDeep78Advisory(t *testing.T) {
	b := New("desk", 4)
	a := Task{ID: "A", Status: Running, WriteScopes: []string{"lib", "lib/price.go"}}
	b.tasks = []Task{a, {ID: "B", Status: Pending, Revision: 5, BlockedBy: []string{"A"}, WriteScopes: []string{"lib/price.go"}}}
	first := b.View(b.tasks[1])
	if first.Ready || len(first.Warnings) != 1 {
		t.Fatal("重叠两次，只提示一次")
	}
	b.tasks[0].Status = Completed
	second := b.View(b.tasks[1])
	t.Logf("B 仍是 v%d，ready %v → %v", second.Revision, first.Ready, second.Ready)
	if !second.Ready || len(second.Warnings) != 0 || second.Revision != 5 {
		t.Fatal("完成 A 后重新计算 B 的视图")
	}
	if !Overlap("lib/price.go", "lib") || !Overlap("lib", "lib/price.go") || Overlap("library", "lib") {
		t.Fatal("需要路径段边界")
	}
	for _, v := range []string{"./../lib", "lib//x", "C:\\lib", "/pkg", "././lib"} {
		if _, err := NormalizeScope(v); err == nil {
			t.Errorf("不应修复 %s", v)
		}
	}
}
