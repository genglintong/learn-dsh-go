package spill

import (
	"reflect"
	"testing"
)

func TestDeep66RetainBlocks(t *testing.T) {
	picture := Block{Image: &Picture{Tokens: 19, Link: "link"}}
	a, b, c := Block{Text: "ABCD"}, Block{Text: "中😀"}, Block{Text: "EFGH"}
	for _, tc := range []struct {
		all             []Block
		n               int
		head, tail      []Block
		missing, images int
	}{
		{[]Block{a, b, picture, c}, 10, []Block{a}, []Block{c}, 7, 1},
		{[]Block{a, picture, b, c}, 20, []Block{a}, []Block{b, c}, 0, 1},
		{[]Block{picture, b, picture, c}, 38, []Block{picture}, []Block{c}, 7, 1},
		{[]Block{{Text: "abc😀xyz"}}, 10, []Block{{Text: "abc"}}, []Block{{Text: "xyz"}}, 4, 0},
		{[]Block{{Text: "abcdef"}}, 10, []Block{{Text: "abcd"}}, []Block{{Text: "ef"}}, 0, 0},
		{[]Block{picture}, 18, nil, nil, 0, 1},
	} {
		got := Retain(tc.all, tc.n)
		t.Logf("预算 %d → 头 %d 块 尾 %d 块 省略 %d 字节与 %d 张图", tc.n, len(got.Head), len(got.Tail), got.OmittedBytes, got.OmittedImages)
		if !reflect.DeepEqual(got.Head, tc.head) || !reflect.DeepEqual(got.Tail, tc.tail) || got.OmittedBytes != tc.missing || got.OmittedImages != tc.images {
			t.Errorf("切分不符 %+v", got)
		}
	}
}
