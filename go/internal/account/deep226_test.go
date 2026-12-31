package account

import (
	"strings"
	"testing"
)

func TestDeep226Notice(t *testing.T) {
	good := `{"id":"test","created_at":"2026-01-01T10:01:02Z","display_until":null,"title":"","body":"","actions":[{"label":"go","style":"primary","target":{"type":"app_route","name":"account"}}],"data":{}}`
	n, ok := parseNotice([]byte(good))
	if !ok || len(n.Actions) != 1 || n.Actions[0].Target.Name != "account" || string(n.Data) != "{}" {
		t.Fatal("合法动作和附带数据")
	}
	for _, value := range []string{"account", "app_route", "primary", "created_at", "display_until", "2026-01-01"} {
		if _, ok := parseNotice([]byte(strings.Replace(good, value, "wrong", 1))); ok {
			t.Fatal("不受支持的通知", value)
		}
	}
}
