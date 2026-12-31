package skills

import (
	"slices"
	"testing"
)

func TestDeep55CatalogMemory(t *testing.T) {
	r := Registry{Config: Config{DescriptionLimit: 6, Exclude: map[string]bool{"hidden": true}}}
	empty := Snapshot{Complete: true}
	if r.Catalog(empty, nil, false) != nil {
		t.Fatal("无技能的新会话不发目录")
	}
	s := Snapshot{Complete: true, selected: map[string]candidate{
		"z":      {Model: true, Description: "a    bcd"},
		"a":      {Model: true, Description: "出😀口价格测试"},
		"hidden": {Model: true}, "manual": {User: true},
	}}
	list := r.Catalog(s, nil, false)
	if list == nil || list.Update || !slices.Equal(list.Entries, []Entry{{"a", "出😀..."}, {"z", "a bcd"}}) {
		t.Fatalf("目录内容或计数单位有误 %+v", list)
	}
	if r.Catalog(s, list, true) != nil {
		t.Fatal("已见过这份摘要")
	}
	if c := r.Catalog(s, nil, true); c == nil || !c.Update {
		t.Fatal("压缩隐藏了目录，仍有发布历史")
	}
	withdrawn := r.Catalog(empty, list, true)
	if withdrawn == nil || !withdrawn.Update || withdrawn.Entries == nil || len(withdrawn.Entries) != 0 {
		t.Fatal("缺少显式撤销")
	}
	if r.Catalog(empty, withdrawn, true) != nil {
		t.Fatal("撤销不应反复发送")
	}
	pending := r.Catalog(Snapshot{}, withdrawn, true)
	if pending == nil || !pending.Incomplete || !pending.Update {
		t.Fatal("条目虽都为空，状态已改变")
	}
	if c := r.Catalog(empty, pending, true); c == nil || c.Incomplete {
		t.Fatal("确认可读时要清除不完整状态")
	}
	t.Log("首次 → 相同跳过 → 压缩后更新 → 撤销 → 跳过 → 未知 → 确认为空")
}
