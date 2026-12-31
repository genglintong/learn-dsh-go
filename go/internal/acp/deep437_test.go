package acp

import (
	"slices"
	"testing"
)

func TestDeep437Blocks(t *testing.T) {
	rows := []any{Fields{"type": "text", "text": "a"}, Fields{"type": "resource_link", "name": "价签", "uri": "file:///p"}, Fields{"type": "image", "data": "YQ==", "mimeType": "image/png"}, Fields{"type": "text", "text": "b"}}
	want := []Block{{Type: "text", Text: "a\n[resource_link name=\"价签\" uri=\"file:///p\"]\n"}, {Type: "image", Data: "YQ==", MimeType: "image/png"}, {Type: "text", Text: "b"}}
	if got, e := Content(rows, true); e != nil || !slices.Equal(got, want) {
		t.Fatalf("拼接结果 %v %v", got, e)
	}
	if got, e := Content(rows, false); e == nil || got != nil {
		t.Fatal("未公告图片")
	}
	for _, b := range []Fields{{"type": "audio"}, {"type": "resource"}, {"type": "image", "mimeType": "image/png", "data": "YQ==" + "\n"}, {"type": "image", "data": "YQ==", "mimeType": "text/plain"}} {
		if got, e := Content(append(rows, b), true); e == nil || got != nil {
			t.Fatal("错误尾块不应留下前缀")
		}
	}
}
