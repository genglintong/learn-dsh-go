package learn

import (
	"testing"
)

func Test142Stage(t *testing.T) {
	if CommandStage(true, true, false, false) != "receipt" {
		t.Fatal("宿主不发送 SDK 完成通知")
	}
	if CommandStage(false, true, true, false) != "error" {
		t.Fatal("已知失败")
	}
	if CommandStage(false, false, true, false) != "wait" {
		t.Fatal("工作还在队列里")
	}
	if CommandStage(false, false, true, true) != "completed" {
		t.Fatal("输入已被消费且工作已完成")
	}
	if CommandStage(false, false, false, false) != "completed" {
		t.Fatal("纯本地查询无需等待其他回合")
	}
}
