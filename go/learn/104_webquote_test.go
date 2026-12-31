package learn

import (
	"testing"
)

func Test104Quote(t *testing.T) {
	const raw = "价签写着 7 元"
	for _, tt := range []struct {
		summary string
		limit   int
		want    string
	}{
		{"   单价 \n 七元   ", 5, "单价 七元"},
		{"价格🌕优惠", 4, "价格…"},
		{"价格🌕优惠", 5, "价格🌕…"},
		{"价格", 1, "…"},
		{" \t ", 1, raw},
	} {
		model, reader := QuoteSource(tt.summary, raw, tt.limit)
		if model != tt.want || reader != raw {
			t.Errorf("希望模型读到 %q、读者看到 %q，得到 %q 与 %q", tt.want, raw, model, reader)
		}
	}
}
