package jobs

import (
	"testing"
)

func TestDeep179Retained(t *testing.T) {
	var b outputRing
	b.append(Chunk{Text: "old"}, 8)
	b.append(Chunk{Text: "X🍐BCDE"}, 8)
	seen := b.readFrom(0)
	if !seen.Lossy || seen.Next != 12 || len(seen.Chunks) != 1 || !seen.Chunks[0].GapBefore || seen.Chunks[0].At != 4 || seen.Chunks[0].Text != "🍐BCDE" {
		t.Fatal(seen)
	}
	b.trim(6)
	after := b.readFrom(8)
	if after.Lossy || len(after.Chunks) != 1 || after.Chunks[0].Text != "BCDE" || after.Chunks[0].At != 8 || !after.Chunks[0].GapBefore {
		t.Fatal(after)
	}
}
