package learn

import (
	"testing"
)

func Test133Evidence(t *testing.T) {
	e := PowerEvidence{NativePrompt: true, Quiet: true}
	if PowerInput(e) != "wait" {
		t.Fatal("typing before the line discipline is ready")
	}
	e.Raw = true
	if PowerInput(e) != "bootstrap" {
		t.Fatal("never sent prompt setup")
	}
	e.Sent = true
	if PowerInput(e) != "wait" {
		t.Fatal("old prompt reused")
	}
	e.Marked = true
	e.Complete = true
	if PowerInput(e) != "wait" {
		t.Fatal("child owns input")
	}
	e.Owner = true
	if PowerInput(e) != "ready" {
		t.Fatal("real prompt missed")
	}
	e.Quiet = false
	if PowerInput(e) != "wait" {
		t.Fatal("still writing")
	}
}
