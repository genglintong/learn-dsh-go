package learn

import (
	"testing"
)

func Test247Failure(t *testing.T) {
	for _, c := range []struct {
		revoked bool
		code    string
		status  int
		next    string
		reject  bool
	}{
		{false, "QUOTA", 402, "账号额度不足", false}, {false, "QUOTA", 0, "账号额度不足", false},
		{false, "AUTH", 401, "授权已失效", true}, {true, "AUTH", 401, "需要登录", false},
		{false, "LIMIT", 429, "LIMIT", false},
	} {
		if got, reject := AccountResult(c.revoked, c.code, c.status); got != c.next || reject != c.reject {
			t.Fatal("错误码与撤销动作没有对应")
		}
	}
}
