package main

import (
	"dsh-lesson/internal/projection"
	"testing"
)

func TestDeep203Prompt(t *testing.T) {
	var state any = cellObject{"sections": []any{}, "complete": false, "needsRebuild": false}
	edit := func(reset bool, n int, op string) {
		t.Helper()
		row := cellObject{"name": "price", "order": 2, "contentIndex": n, "state": op}
		msg := cellObject{"source": cellObject{"sections": []any{row}, "complete": true, "reset": reset}, "content": []any{cellObject{"text": "7"}, cellObject{"text": "8"}}}
		next, err := foldSections(state, projection.Event{Type: "system/message", Data: cellObject{"message": msg}})
		if err != nil || !validSections(next) {
			t.Fatal("还原提示片段", err)
		}
		state = next
	}
	edit(false, 0, "active")
	edit(false, 1, "active")
	rows := cellArray(cellMap(state)["sections"])
	if len(rows) != 1 || cellMap(rows[0])["text"] != "8" {
		t.Fatal("同名段保留最后的文本")
	}
	state, _ = foldSections(state, projection.Event{Type: "compaction/summary"})
	if cellMap(state)["needsRebuild"] != true {
		t.Fatal("摘要使提示需要重建")
	}
	edit(false, 8, "retired")
	if len(cellArray(cellMap(state)["sections"])) != 0 {
		t.Fatal("撤下旧段无须读取正文")
	}
	edit(true, 0, "active")
	if cellMap(state)["needsRebuild"] != false {
		t.Fatal("完整重建后应清除标志")
	}
}
