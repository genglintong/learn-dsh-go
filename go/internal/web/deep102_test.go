package web

import (
	"slices"
	"testing"
)

func TestDeep102Input(t *testing.T) {
	for _, raw := range [][]any{nil, {" "}, {"p", 1}, {"p", "p", "p"}} {
		ready, e := parseQueries(raw, 2)
		if ready != nil || e == nil || e.Code != "INVALID_ARGS" {
			t.Errorf("非法输入 %v 不应产生可发出的请求", raw)
		}
	}
	ready, e := parseQueries([]any{"b", "b", " a ", "a"}, 4)
	if e != nil || !slices.Equal(ready, []string{"b", " a ", "a"}) {
		t.Fatalf("查询顺序或正文改变 %q", ready)
	}
}
