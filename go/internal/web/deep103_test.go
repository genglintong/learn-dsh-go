package web

import (
	"slices"
	"testing"
)

func TestDeep103Merge(t *testing.T) {
	a := Source{URL: "https://shop.example/a", Title: "first"}
	b := Source{URL: "https://shop.example/b"}
	c := Source{URL: "https://shop.example/c"}
	other := Source{URL: a.URL, Title: "later"}
	batch := []Result{{Sources: []Source{a, b}}, {Sources: []Source{c, other}}}
	got := mergeResults(batch, 3)
	if !slices.Equal(got.Sources, []Source{a, c, b}) || got.Truncated {
		t.Errorf("交错和首次去重后应为 A C B，得到 %+v", got)
	}
	got = mergeResults(batch, 2)
	if !slices.Equal(got.Sources, []Source{a, c}) || !got.Truncated {
		t.Errorf("上限 2 应保留两组第一条并提示截断，得到 %+v", got)
	}
	batch[1].Truncated = true
	if !mergeResults(batch, 3).Truncated {
		t.Fatal("服务已截断的事实丢失了")
	}
}
