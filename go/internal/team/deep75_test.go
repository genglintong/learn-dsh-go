package team

import (
	"encoding/json"
	"testing"
)

func stored(id string, rev int64) json.RawMessage {
	raw, _ := json.Marshal(Event{2, "desk", Task{ID: id, Revision: rev, Subject: "报价", Description: "算出三件总价", Status: Pending, BlockedBy: []string{}, WriteScopes: []string{}}})
	return raw
}
func TestDeep75Projection(t *testing.T) {
	b := New("desk", 8)
	b.Replay("team/task", stored("task-7", 1))
	if !b.Enabled || b.next != 8 || b.failure != "" {
		t.Fatal("旧档的第一条任务应开启共享，下一张是 task-8")
	}
	b.Replay("team/mode", []byte(`{"enabled":false}`))
	b.Replay("team/task", stored("task-7", 2))
	if b.Enabled || len(b.tasks) != 1 {
		t.Fatal("关闭不删除已有任务，写记录不能反向打开开关")
	}
	b.Replay("team/task", stored("task-7", 4))
	b.Replay("team/task", stored("task-7", 3))
	if b.failure == "" || b.tasks[0].Revision != 2 {
		t.Fatal("不允许跳号或用迟到的版本消掉错误")
	}
	t.Log(b.failure)
}
func TestDeep75Foreign(t *testing.T) {
	b := New("other", 3)
	b.Replay("team/task", stored("task-4", 1))
	if b.Selected || b.next != 1 {
		t.Fatal("别的根不能占用自己的序号")
	}
	b.Replay("team/task", []byte(`{"version":2,"teamId":"other","task":{}}`))
	if b.failure == "" {
		t.Fatal("缺少快照字段")
	}
}
