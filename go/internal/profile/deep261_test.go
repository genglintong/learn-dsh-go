package profile

import (
	"testing"
)

func TestDeep261Symbol(t *testing.T) {
	_, items, err := documentOf([]byte("- id: price\n  config:\n    from: !!js 2 + 3\n    text: '2 + 3'\n"))
	if err != nil || len(items) != 1 {
		t.Fatal("表达式应该能以数据形式读出")
	}
	fields := config(items[0]["config"])
	if config(fields["from"])["__jsExpr"] != "2 + 3" || fields["text"] != "2 + 3" {
		t.Fatal("保留符号身份与原文")
	}
	for _, bad := range []string{"- id: a\n  id: b\n", "- id: a\n  config: !other x\n", "- id: &key a\n", "- id: a\n---\n[]\n"} {
		if _, _, err := documentOf([]byte(bad)); err == nil {
			t.Fatal("不支持的输入必须拒绝")
		}
	}
}
