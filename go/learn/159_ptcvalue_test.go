package learn

import (
	"testing"
)

func Test159Value(t *testing.T) {
	n, body, ok := ReadValue(" 7 ", "1: 7", false)
	if !ok || n != 7 || body != "1: 7" {
		t.Fatal(n, body, ok)
	}
	if _, s, ok := ReadValue("7", "unavailable", true); ok || s != "" {
		t.Fatal("failure treated as value")
	}
	if _, s, ok := ReadValue("ink", "label", false); ok || s != "label" {
		t.Fatal("kept invalid number")
	}
}
