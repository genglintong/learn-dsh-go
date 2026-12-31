package ptc

import (
	"testing"
)

func TestDeep160Costs(t *testing.T) {
	l := ledger{left: 9}
	l.add(chunk{Text: "中\n"}, nil)
	if l.text.String() != "中\n" || l.truncated || l.left != 2 {
		t.Fatal(l.text.String(), l.truncated, l.left)
	}
	l.add(chunk{Text: "X"}, nil)
	l.add(chunk{Text: "ignored"}, nil)
	if !l.truncated || l.text.String() != "中\n" {
		t.Fatal(l.text.String())
	}
	small := ledger{left: 6}
	small.add(chunk{Text: "😀a"}, nil)
	if !small.truncated || small.text.String() != "😀" {
		t.Fatal("bad rune")
	}
}
