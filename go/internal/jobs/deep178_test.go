package jobs

import (
	"testing"
)

func TestDeep178Offset(t *testing.T) {
	var b outputRing
	b.append(Chunk{Text: "价7", Channel: "stdout"}, 32)
	b.append(Chunk{Text: "Q", Channel: "stderr"}, 32)
	v := b.readFrom(1)
	if v.Next != 5 || v.Lossy || len(v.Chunks) != 2 || v.Chunks[0].At != 0 || v.Chunks[0].Text != "价7" {
		t.Fatal(v)
	}
	v.Chunks[0].Text = "changed"
	if got := b.readFrom(0); got.Chunks[0].Text != "价7" {
		t.Fatal("view changed source")
	}
	if got := b.readFrom(4); len(got.Chunks) != 1 || got.Chunks[0].At != 4 {
		t.Fatal(got)
	}
	if got := b.readFrom(8); len(got.Chunks) != 0 || got.Next != 5 || got.Lossy {
		t.Fatal(got)
	}
}
