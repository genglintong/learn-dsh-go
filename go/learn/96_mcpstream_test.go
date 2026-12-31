package learn

import (
	"io"
	"strings"
	"testing"
)

func Test96PacketIsNotEvent(t *testing.T) {
	wire := io.MultiReader(strings.NewReader(": ok\r\n\r\nda"), strings.NewReader("ta: {\"id\":1,\"result\":{\"text\":\"wrong\"}}\n\ndata: {\"id\":2,\r\ndata: \"result\":{\"text\":\"right\"}}\r\n\r\n"))
	if text, ok := ReadEvent(wire, 2); !ok || text != "right" {
		t.Fatal("failed to join data lines")
	}
	if _, ok := ReadEvent(strings.NewReader("data: {\"id\":2,\"result\":{}}\n"), 2); ok {
		t.Fatal("EOF cannot stand in for the empty line")
	}
}
