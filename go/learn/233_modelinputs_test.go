package learn

import (
	"slices"
	"testing"
)

func Test233Input(t *testing.T) {
	known := []string{"image", "audio", "image", "text"}
	if !slices.Equal(UsableInputs(true, known, nil), []string{"image", "text"}) {
		t.Fatal("不能把未知输入或重复项放进请求")
	}
	if !slices.Equal(UsableInputs(true, nil, nil), []string{"text"}) {
		t.Fatal("缺省时接收文本")
	}
	if len(UsableInputs(true, known, []string{"image"}))+len(UsableInputs(false, known, nil))+len(UsableInputs(true, []string{}, nil)) != 0 {
		t.Fatal("不能使用没有合法输入输出的模型")
	}
}
