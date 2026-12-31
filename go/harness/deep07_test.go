package harness

import (
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

func TestDeep07ProviderStream(t *testing.T) {
	frame := func(json string) string { return "data: " + json + "\r\n\r\n" }
	const end = "data: [DONE]\n\n"
	a := frame(`{"choices":[{"index":9,"delta":{"content":"略"}},{"index":0,"delta":{"content":"报价","tool_calls":[{"index":1,"id":"b","type":"function","function":{"name":"catalog_","arguments":"{\"quantity\":"}}]}}]}`)
	b := frame(`{"choices":[{"index":0,"finish_reason":"tool_calls","delta":{"tool_calls":[{"index":0,"id":"a","type":"function","function":{"name":"catalog_status","arguments":"{}"}},{"index":1,"function":{"name":"total","arguments":"3}"}}]}}]}`)
	good := a + b + end
	m, err := readAssistant(iotest.OneByteReader(strings.NewReader(good)))
	if err != nil || m.Role != "assistant" || m.Content != "报价" || len(m.ToolCalls) != 2 || m.ToolCalls[0] != toolCall("a", "catalog_status", "{}") || m.ToolCalls[1] != toolCall("b", "catalog_total", `{"quantity":3}`) {
		t.Fatalf("逐字节输入，两个调用按 index 排序，实际文本 %q，调用数 %d，错误 %v", m.Content, len(m.ToolCalls), err)
	}
	for _, tt := range []struct{ why, text string }{
		{"缺终止帧", a + b}, {"只有终止帧", end}, {"损坏的 UTF-8", strings.Replace(good, "报价", "\xff", 1)},
		{"输出被截断", strings.Replace(good, `"finish_reason":"tool_calls"`, `"finish_reason":"length"`, 1)},
		{"错误对象", a + frame(`{"error":{"message":"fixture"}}`) + end},
		{"缺 index", strings.Replace(good, `"index":1,`, "", 1)},
		{"槽位溢出", strings.Replace(good, `"index":1,`, `"index":128,`, 1)},
		{"错类型", strings.Replace(good, `"type":"function"`, `"type":"other"`, 1)},
	} {
		t.Run(tt.why, func(t *testing.T) {
			out, err := readAssistant(strings.NewReader(tt.text))
			if !errors.Is(err, Code("provider_stream")) || len(out.ToolCalls) > 0 || out.Content != "" {
				t.Fatal("损坏的流不得交付半个结果")
			}
		})
	}
}
