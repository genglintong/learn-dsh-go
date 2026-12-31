package learn

import (
	"testing"
)

func Test228Pending(t *testing.T) {
	if PendingRefresh("", "identity", false) != "" || PendingRefresh("", "identity", true) != "snapshot" {
		t.Fatal("身份订阅边界")
	}
	pending := PendingRefresh("snapshot", "credentials-changed", false)
	if pending != "credentials-changed" || PendingRefresh(pending, "snapshot", false) != pending {
		t.Fatal("凭据变化不能被刷新覆盖")
	}
}
