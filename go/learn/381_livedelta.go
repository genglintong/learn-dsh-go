package learn

import "strings"

// 空片段没有新内容。done 表示本次流已结束。
func LiveNote(chunks []string, done bool) string {
	var out strings.Builder
	for _, text := range chunks {
		if text == "" {
			continue
		}
		if out.Len() == 0 {
			out.WriteString("进度\n")
		}
		out.WriteString(text)
	}
	if done && out.Len() > 0 && !strings.HasSuffix(out.String(), "\n") {
		out.WriteByte('\n')
	}
	return out.String()
}
