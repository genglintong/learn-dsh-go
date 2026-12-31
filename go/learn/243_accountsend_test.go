package learn

import (
	"testing"
)

func Test243Call(t *testing.T) {
	if AdmitCall(true, "", true) != "发送" || AdmitCall(true, "请升级", true) != "请升级" {
		t.Fatal("核对拒绝表")
	}
	if AdmitCall(false, "请升级", true) != "需要登录" || AdmitCall(true, "", false) != "需要登录" {
		t.Fatal("凭据缺失或目标不在授权内时停止发送")
	}
}
