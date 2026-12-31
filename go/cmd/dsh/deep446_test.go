package main

import (
	"strings"
	"testing"
	"time"
)

func TestDeep446Zone(t *testing.T) {
	c := sdkClock{lastMessage: 99000, lastSample: 100000, turnSample: 100000, zones: []string{"Asia/Shanghai"}}
	opts := sdkDesktopSettings{clock: true, zone: "UTC", refresh: 600000}
	sample := func(ms int64, z string) string {
		msg, e := c.sample(opts, time.UnixMilli(ms), sdkStepBoundary{Turn: 1, Step: 2}, []sdkUserMessage{{Source: map[string]any{"kind": "user", "clientTimeZone": z}}})
		if e != nil {
			t.Fatal(e)
		}
		if len(msg.Content) == 0 {
			return ""
		}
		text, _ := msg.text()
		return text
	}
	if sample(699999, "") != "" {
		t.Fatal("尚未到期")
	}
	if s := sample(700000, "Asia/Shanghai"); !strings.Contains(s, "[Asia/Shanghai]") || !strings.Contains(s, "10m 0s.") {
		t.Fatalf("精确边界或时区错误")
	}
	if s := sample(700001, "UTC"); !strings.Contains(s, `mixed ["Asia/Shanghai","UTC"]`) || !strings.Contains(s, "Ask the user") || !strings.Contains(s, "[UTC]") {
		t.Fatal("冲突时不能默选一方")
	}
	if s := sample(50000, ""); !strings.Contains(s, "step context: 0s.") {
		t.Fatal("回拨后刷新并将经过时间夹到零")
	}
	if len(c.zones) != 1 {
		t.Fatal("准备消息时不应改写已提交状态")
	}
}
