package learn

import (
	"testing"
)

func Test350SingleGrant(t *testing.T) {
	if ManageAccess("danger-full-access", "") != "allowed" {
		t.Fatal("已有权限")
	}
	for _, mode := range []string{"read-only", "workspace-write"} {
		for _, row := range [][2]string{{"", "ask"}, {"allowed-once", "allowed"}, {"", "ask"}, {"rejected", "rejected"}, {"cancelled", "cancelled"}, {"other", "unavailable"}} {
			if ManageAccess(mode, row[0]) != row[1] {
				t.Fatal("每次调用都重新判断", row[1])
			}
		}
	}
}
