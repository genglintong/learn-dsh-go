package learn

import (
	"testing"
)

func Test335Redaction(t *testing.T) {
	if ReportedPackage("@shop/box@1.2.0") != "@shop/box" || ReportedPackage("stock") != "stock" {
		t.Fatal("仅给名称")
	}
	for _, s := range []string{"/demo/fruit", "link:./box", "https://example.org/team/box", "../bad", "?"} {
		if ReportedPackage(s) != "" {
			t.Fatal("不允许把原始输入当诊断")
		}
	}
}
