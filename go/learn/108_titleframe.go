package learn

import (
	"bytes"
	"encoding/json"
)

type TitleLine struct {
	Seq  int    `json:"seq"`
	Text string `json:"text"`
}

func FrameTitle(seq int, text string, limit int) (string, bool) {
	var buf bytes.Buffer
	buf.WriteString("Generate the session title from this JSON array of human messages:\n")
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode([]TitleLine{{seq, text}}) != nil {
		return "", false
	}
	frame := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	if len(frame) > limit {
		return "", false
	}
	return string(frame), true
}
