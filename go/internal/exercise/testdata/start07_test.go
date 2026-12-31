package proof

import (
	"strings"
	"testing"

	"dsh-lesson/learn"
)

func TestProof07(t *testing.T) {
	// One complete text event. Try dropping the final frame first.
	frame := `data: {"choices":[{"index":0,"delta":{"content":"ok"}}]}` + "\n\n"
	reply, err := learn.DecodeSSE(strings.NewReader(frame + "data: [DONE]\n\n"))
	if err != nil || reply.Text != "ok" {
		t.Fatal("完整文本应可交付")
	}
}
