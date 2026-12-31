package web

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDeep100Cut(t *testing.T) {
	for _, input := range []string{"", "abc", "单价🌕七元", "🧑‍💻", "á"} {
		for i := 0; i <= units(input)+1; i++ {
			got, cut := clip(input, i)
			if !utf8.ValidString(got) || !strings.HasPrefix(input, got) || units(got) > i || cut != (got != input) {
				t.Fatalf("%q 在预算 %d 返回 %q，截断 %v", input, i, got, cut)
			}
			if cut {
				r, _ := utf8.DecodeRuneInString(input[len(got):])
				if units(got)+units(string(r)) <= i {
					t.Fatalf("预算 %d 还能放下 %q", i, r)
				}
			}
		}
	}
	page := Page{URL: "https://shop.example/price", Status: 200, Body: strings.Repeat("铅笔🌕", 100)}
	out := RenderFetch(page, 225)
	if !strings.HasSuffix(out.Text, footer) || units(out.Text) > 225 || out.Meta["truncated"] != true {
		t.Fatal("正文和截断说明需要共享一个预算")
	}
}
