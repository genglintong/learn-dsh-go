package learn

import (
	"encoding/json"
	"fmt"
	"io"
)

// WriteSchemaStatus 在 stdout 写一份可消费的 JSON，在 stderr 写一条
// 已清理过的诊断。文档完整性与有没有诊断是两个独立条件。
func WriteSchemaStatus(out, diagnostic io.Writer, complete bool, note string) int {
	doc := map[string]any{"x-cordis": map[string]bool{"complete": complete}}
	if json.NewEncoder(out).Encode(doc) != nil {
		return 1
	}
	if note != "" {
		fmt.Fprintln(diagnostic, note)
	}
	if !complete {
		return 1
	}
	return 0
}
