package main

import (
	"dsh-lesson/internal/pwsh"
	"testing"
)

func TestDeep136Render(t *testing.T) {
	if s := renderTerminalResult("A🍎Z", "[exit code: 7]", 2, false, true); s != "A"+pwsh.Clipped+"\n[exit code: 7]" {
		t.Fatal("status outside the clip budget")
	}
	if s := renderTerminalResult("A🍎", "", 3, true, true); s != bashLostPrefix+"A🍎"+pwsh.Clipped {
		t.Fatal("lost prefix not reported")
	}
	if s := renderTerminalResult("🍎", "", 1, false, false); s != bashClippedText {
		t.Fatal("wrong Bash instruction")
	}
	if s := renderTerminalResult("", "fail", 2, false, true); s != "fail" {
		t.Fatal("unexpected leading newline")
	}
}
