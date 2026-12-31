package harness

import (
	"testing"
)

func TestDeep246Projection(t *testing.T) {
	base, extra := ToolSchema{Name: "list"}, ToolSchema{Name: "total"}
	history := &ToolHistory{Tools: []ToolSchema{base}}
	var messages []Message
	for i, id := range []string{"A", "B", "C"} {
		op, add := "tool-addition", []ToolSchema{extra}
		if i == 1 {
			op, add = "tool-removal", nil
		}
		history.Updates = append(history.Updates, ToolUpdate{ID: id, Additions: add})
		messages = append(messages, Message{Role: "developer", Developer: &DeveloperMessage{ID: id, Changes: []ToolChange{{Type: op, ToolName: "total"}}}})
	}
	for mode, want := range map[string]string{"in-history": "ABC", "addition-only": "C", "": ""} {
		result, tools := projectMessageTools(mode, messages, []ToolDefinition{{Function: base}, {Function: extra}}, history)
		got := ""
		for _, m := range result {
			got += m.Developer.ID
		}
		if got != want || len(tools) != 2 || tools[1].DeferLoading != (want != "") {
			t.Fatal("历史选择或声明表错误", mode)
		}
	}
	if kept, _ := projectMessageTools("in-history", messages[1:], nil, history); len(kept) != 0 {
		t.Fatal("历史不完整时不能引用未提供的声明")
	}
}
