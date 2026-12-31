package learn

import (
	"testing"
)

func Test353MissingOrFalse(t *testing.T) {
	off, on := false, true
	if ManagementReply("stock", nil, true) != "INVALID_ARGS" {
		t.Fatal("缺失不等于关闭")
	}
	if ManagementReply("missing", &off, false) != "unknown-plugin" {
		t.Fatal("有效请求找不到目标")
	}
	if ManagementReply("stock", &off, true) != "disable" || ManagementReply("stock", &on, true) != "enable" {
		t.Fatal("保留布尔值")
	}
}
