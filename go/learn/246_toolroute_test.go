package learn

import (
	"strings"
	"testing"
)

func Test246Changes(t *testing.T) {
	input := []string{"+", "+", "-", "-", "+"}
	for mode, want := range map[string]string{"in-history": "+-+", "addition-only": "+", "leading-only": ""} {
		if strings.Join(ToolProjection(mode, input), "") != want {
			t.Fatal("重复激活、移除和重置没有分开")
		}
	}
	if len(ToolProjection("addition-only", input[:3])) != 0 {
		t.Fatal("重建后留有旧的加入动作")
	}
}
