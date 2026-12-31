package learn

import (
	"testing"
)

func Test171Schema(t *testing.T) {
	fields := []string{"price", "qty"}
	if !RequiredKeys("object", fields, []string{"price"}) || !RequiredKeys("object", nil, nil) {
		t.Fatal("合法")
	}
	if RequiredKeys("array", nil, nil) || RequiredKeys("object", fields, []string{"price", "cost"}) {
		t.Fatal("无效")
	}
}
