package learn

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
)

// ReadEvent projects one text field from a complete SSE message.
func ReadEvent(input io.Reader, want int) (string, bool) {
	scanner := bufio.NewScanner(input)
	var parts []string
	for scanner.Scan() {
		line := scanner.Text()
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			parts = append(parts, strings.TrimPrefix(data, " "))
		}
		if line != "" || len(parts) == 0 {
			continue
		}
		var msg struct {
			ID     int
			Result *struct{ Text string }
		}
		err := json.Unmarshal([]byte(strings.Join(parts, "\n")), &msg)
		parts = nil
		if err == nil && msg.ID == want && msg.Result != nil {
			return msg.Result.Text, true
		}
	}
	return "", false
}
