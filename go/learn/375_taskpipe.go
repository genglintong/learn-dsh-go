package learn

import (
	"io"
	"strings"
)

func InputTask(task string, in io.Reader) (string, bool) {
	if task != "-" {
		return task, strings.TrimSpace(task) != ""
	}
	raw, err := io.ReadAll(in)
	if err != nil {
		return "", false
	}
	text := strings.ToValidUTF8(string(raw), "�")
	return text, strings.TrimSpace(text) != ""
}
