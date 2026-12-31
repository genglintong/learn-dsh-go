package main

import (
	"dsh-lesson/harness"
	"testing"
)

func TestDeep159Reply(t *testing.T) {
	meta := map[string]any{"path": "unit.txt", "offset": 1, "lines": []any{"7"}, "totalLines": 1, "lang": "text"}
	row := map[string]any{}
	result := programReply(row, 1, "read", harness.ToolOutput{Text: "1: 7", Meta: meta})
	if result.ID != 1 || result.Display != "1: 7" || result.Error != "" || row["isError"] != false {
		t.Fatal(result)
	}
	v, ok := result.Value.(map[string]any)
	if !ok || v["path"] != "unit.txt" || v["lang"] != nil || row["meta"].(map[string]any)["lang"] != "text" {
		t.Fatal(v)
	}
	row = map[string]any{}
	failure := programReply(row, 2, "read", harness.ToolOutput{Text: "Error: absent", Code: "FS_NOT_FOUND", ErrorName: "FsError"})
	if failure.Error != "absent" || failure.Value != nil || row["isError"] != true || row["error"] == nil {
		t.Fatal(failure)
	}
}
