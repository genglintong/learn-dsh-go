package learn

import (
	"testing"
)

func Test329Exact(t *testing.T) {
	n, v, ok := VersionPair("@shop/apple@1.2.3", "0.2.3-alpha.3")
	if !ok || n != "@shop/apple" || v != "1.2.3" {
		t.Fatal("最后一个分隔符")
	}
	for _, key := range []string{"@shop/apple", "apple@1", "apple@1.2", "apple@^1.0.0", "apple@v1.0.0"} {
		if _, _, ok = VersionPair(key, "1.0.0"); ok {
			t.Fatal("需要精确版本")
		}
	}
	if _, _, ok = VersionPair("box@1.0.0", "next"); ok {
		t.Fatal("也要限制宿主版本")
	}
}
