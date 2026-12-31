package jobs

import (
	"testing"
)

func TestDeep177Consume(t *testing.T) {
	task := job{result: "42", taskCancel: func() {}}
	if got := task.read(); got != "42" {
		t.Fatal(got)
	}
	if got := task.read(); got != "" {
		t.Fatal(got)
	}
	var command job
	command.buffer.push(false, []byte("hello"), 100)
	if got := command.read(); got != "hello" {
		t.Fatal(got)
	}
	if command.read() != "" {
		t.Fatal("replay")
	}
}
