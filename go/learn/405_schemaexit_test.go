package learn

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

func Test405SchemaStatus(t *testing.T) {
	for _, tc := range []struct {
		complete bool
		note     string
		exit     int
	}{{true, "", 0}, {true, "跳过补丁", 0}, {false, "声明不完整", 1}} {
		var out, diag bytes.Buffer
		code := WriteSchemaStatus(&out, &diag, tc.complete, tc.note)
		var decoded map[string]map[string]bool
		if json.Unmarshal(out.Bytes(), &decoded) != nil {
			t.Fatal("标准输出只能包含一个 JSON 文档")
		}
		value, exists := decoded["x-cordis"]["complete"]
		if !exists || value != tc.complete || code != tc.exit {
			t.Error("标记必须存在，退出码取决于完整性")
		}
		if tc.note == "" && diag.Len() != 0 || tc.note != "" && diag.String() != tc.note+"\n" {
			t.Error("说明独占诊断通道")
		}
	}
	if WriteSchemaStatus(learnClosedWriter{}, io.Discard, true, "") == 0 {
		t.Error("文档未写成时不能报告成功")
	}
}

type learnClosedWriter struct{}

func (learnClosedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
