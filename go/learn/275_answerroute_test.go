package learn

import (
	"testing"
)

func Test275Route(t *testing.T) {
	old := ReplyRoute{"account", "shop"}
	attempted := ReplyRoute{"api", "shop"}
	fallback := ReplyRoute{"api", "other"}
	if SummaryProvider(old, attempted, fallback) != old {
		t.Fatal("同名模型也要保留原来的提供方")
	}
	for _, partial := range []ReplyRoute{{}, {"account", ""}, {"", "shop"}} {
		if SummaryProvider(partial, attempted, fallback) != attempted {
			t.Fatal("回答不完整时先找最后一次请求")
		}
		if SummaryProvider(partial, partial, fallback) != fallback {
			t.Fatal("历史不完整时不可拼接两份来源")
		}
	}
}
