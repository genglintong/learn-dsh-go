package learn

import (
	"testing"
)

func Test196Former(t *testing.T) {
	if !AllowFormerTitle(true, 3, 4) || !AllowFormerTitle(true, 0, 4) {
		t.Fatal("允许较早格式的标题")
	}
	if AllowFormerTitle(true, 4, 4) || AllowFormerTitle(true, 5, 4) || AllowFormerTitle(false, 3, 4) {
		t.Fatal("不能从相同格式、未来版本或其他会话借标题")
	}
}
