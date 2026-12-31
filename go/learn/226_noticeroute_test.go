package learn

import (
	"testing"
)

func Test226Action(t *testing.T) {
	if !NoticeAction("primary", "app_route", "account") || !NoticeAction("secondary", "dismiss", "") {
		t.Fatal("合法动作")
	}
	if NoticeAction("primary", "open_url", "account") || NoticeAction("primary", "app_route", "edit") || NoticeAction("third", "dismiss", "") {
		t.Fatal("未知动作要过滤")
	}
}
