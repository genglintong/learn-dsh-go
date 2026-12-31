package jobs

import (
	"testing"
)

func TestDeep180Unread(t *testing.T) {
	j := job{status: "completed", settledLimit: 4}
	j.ring.append(Chunk{Text: "A🍐BCDE"}, 8)
	j.retainForReader()
	if j.ring.earliest != 1 || j.cursor != 0 {
		t.Fatal(j.ring.earliest, j.cursor)
	}
	j.advanceCursor()
	if j.ring.earliest != 5 || j.cursor != 9 {
		t.Fatal(j.ring.earliest, j.cursor)
	}
}
