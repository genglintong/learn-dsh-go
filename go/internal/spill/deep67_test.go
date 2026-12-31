package spill

import (
	"strings"
	"testing"
)

func TestDeep67BudgetAndNotice(t *testing.T) {
	ref := Ref{Locator: "archive/full.txt"}
	body := strings.Repeat("X中😀", 512)
	content := []Block{{Text: body}}
	worst := Notice(ref, len(body), 0)
	minCap := Price(Block{Text: worst})
	if Preview(ref, content, minCap-1) != nil {
		t.Fatal("连提示都放不下，应保留原文")
	}
	just := Preview(ref, content, minCap)
	if len(just) != 1 || just[0].Text != worst {
		t.Fatal("只容得下提示时不能加省略号")
	}
	t.Logf("提示恰好要 %d 个估算 token", minCap)
	const cap = 128
	room := cap - Price(Block{Text: Gap}) - Price(Block{Text: "\n\n" + worst})
	left := FitText(body, (room+1)/2, false)
	right := FitText(body, room/2, true)
	bytes := len(body) - len(left) - len(right)
	short := Preview(ref, content, cap)
	if len(short) != 1 || short[0].Text != left+Gap+right+"\n\n"+Notice(ref, bytes, 0) {
		t.Error("首尾与最终省略字节数不符")
	}
	if content[0].Text != body {
		t.Error("破坏了原文")
	}
	t.Logf("预算 %d，留给正文 %d，省略 %d 字节", cap, room, bytes)
	picture := Block{Image: &Picture{Tokens: 200, Link: "sample"}}
	imgs := Preview(ref, []Block{{Text: "A"}, picture, {Text: "B"}}, 100)
	if len(imgs) != 1 || !strings.Contains(imgs[0].Text, "Omitted 0 bytes. Omitted 1 images.") {
		t.Error("图像单独计数")
	}
}
