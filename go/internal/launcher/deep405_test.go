package launcher

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type unavailableWriter struct{}

func (unavailableWriter) Write(p []byte) (int, error) { return 0, errors.New("closed") }

func TestDeep405Emit(t *testing.T) {
	for _, complete := range []bool{true, false} {
		var out, err bytes.Buffer
		doc := Row{"x-cordis": Row{"complete": complete}, "title": "<quote>"}
		code := emitSchema(&out, &err, doc, []Diagnostic{{"warning", "/2", "limited"}, {"warning", "", "notice"}}, complete)
		var got Row
		if json.Unmarshal(out.Bytes(), &got) != nil || got["title"] != "<quote>" || !strings.HasSuffix(out.String(), "\n") {
			t.Fatal("stdout 必须恰好包含一份可解析文档")
		}
		if err.String() != "dsh: warning: [/2] limited\ndsh: warning: notice\n" {
			t.Error("诊断和位置属于标准错误")
		}
		if (code == 0) != complete {
			t.Error("完整性单独决定成功或失败")
		}
	}
	if emitSchema(unavailableWriter{}, &bytes.Buffer{}, Row{}, nil, true) != 1 {
		t.Error("写出失败不能报告成功")
	}
}
