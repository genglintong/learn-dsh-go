package learn

import (
	"testing"
)

func Test219Join(t *testing.T) {
	for _, v := range []string{"initializing", "waiting-browser", "exchanging", "committing"} {
		if LoginAction(v) != "join" {
			t.Fatal("不能重复启动", v)
		}
	}
	for _, v := range []string{"", "expired", "failed", "cancelled", "succeeded"} {
		if LoginAction(v) != "new" {
			t.Fatal("已结束的尝试不能复用", v)
		}
	}
}
