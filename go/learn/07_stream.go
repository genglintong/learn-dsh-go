package learn

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

var ErrStream = errors.New("incomplete or invalid stream")

type delta struct {
	Content string `json:"content"`
	Calls   []struct {
		Index    *int     `json:"index"`
		ID       string   `json:"id"`
		Function function `json:"function"`
	} `json:"tool_calls"`
}

// DecodeSSE handles one choice. Network reads, SSE events and model messages
// have different boundaries. Only the terminal event publishes the message.
func DecodeSSE(r io.Reader) (Message, error) {
	scan := bufio.NewScanner(io.LimitReader(r, 1<<20))
	var data []string
	var text strings.Builder
	calls := map[int]Call{}
	var order []int
	seen := false
	for scan.Scan() {
		line := scan.Text()
		if line != "" {
			if value, ok := strings.CutPrefix(line, "data:"); ok {
				data = append(data, strings.TrimPrefix(value, " "))
			}
			continue
		}
		if len(data) == 0 {
			continue
		}
		frame := strings.Join(data, "\n")
		data = nil
		if frame == "[DONE]" && seen {
			reply := Message{Role: "assistant", Text: text.String()}
			slices.Sort(order)
			for _, i := range order {
				reply.Calls = append(reply.Calls, calls[i])
			}
			return reply, nil
		}
		var event struct {
			Error   json.RawMessage
			Choices []struct {
				Index  *int
				Delta  delta
				Finish string `json:"finish_reason"`
			}
		}
		if !utf8.ValidString(frame) || json.Unmarshal([]byte(frame), &event) != nil ||
			(len(event.Error) != 0 && string(event.Error) != "null") {
			return Message{}, ErrStream
		}
		for _, choice := range event.Choices {
			if choice.Index == nil || *choice.Index < 0 {
				return Message{}, ErrStream
			}
			if *choice.Index != 0 {
				continue
			}
			if choice.Finish != "" && choice.Finish != "stop" && choice.Finish != "tool_calls" {
				return Message{}, ErrStream
			}
			seen = true
			text.WriteString(choice.Delta.Content)
			for _, part := range choice.Delta.Calls {
				if part.Index == nil || *part.Index < 0 {
					return Message{}, ErrStream
				}
				i := *part.Index
				c, ok := calls[i]
				if !ok {
					order = append(order, i)
				}
				c.ID += part.ID
				c.Name += part.Function.Name
				c.Args = append(c.Args, part.Function.Arguments...)
				calls[i] = c
			}
		}
	}
	return Message{}, ErrStream
}
