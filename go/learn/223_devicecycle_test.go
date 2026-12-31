package learn

import (
	"testing"
)

func Test223Device(t *testing.T) {
	if DeviceStep(false, false) != "create" {
		t.Fatal("第一次写入")
	}
	if DeviceStep(true, true) != "reuse" {
		t.Fatal("第二次读取")
	}
	if DeviceStep(true, false) != "stop" {
		t.Fatal("已存在但格式错误时不能覆盖")
	}
}
