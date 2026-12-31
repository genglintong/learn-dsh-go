package title

import "testing"

func TestDeep108Frame(t *testing.T) {
	for _, in := range []struct{ text, wire string }{
		{"铅笔 \"价\"\n<&>", `铅笔 \"价\"\n<&>`}, {"\u2028\\u2029\u2029", "\u2028\\\\u2029\u2029"},
	} {
		want := "Generate the session title from this JSON array of human messages:\n" + `[{"seq":5,"text":"` + in.wire + `"}]`
		first := Input{5, in.text}
		if got, ok := Frame(first, len(want)); !ok || got != want {
			t.Fatalf("帧边界，得到 %q", got)
		}
		if got, ok := Frame(first, len(want)-1); ok || got != "" {
			t.Fatal("超一字节必须整次放弃")
		}
	}
}

func TestTitlePolicy(t *testing.T) {
	cfg := map[string]any{"targetWords": 5, "targetCjkCharacters": 10, "maxInputBytes": 4096, "maxOutputTokens": 4096, "timeoutMs": 60000}
	if Configure(cfg) == nil {
		t.Fatal("默认策略无效")
	}
	cfg["model"] = "deepseek-v4-flash"
	if Configure(cfg) != nil {
		t.Fatal("缺 provider")
	}
	cfg["provider"] = "deepseek-official"
	if Configure(cfg) == nil {
		t.Fatal("明确的完整路由被拒绝")
	}
	cfg["timeoutMs"] = 0
	if Configure(cfg) != nil {
		t.Fatal("不能使用零超时")
	}
}
