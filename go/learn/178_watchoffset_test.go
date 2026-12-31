package learn

import (
	"slices"
	"testing"
)

func Test178Chunks(t *testing.T) {
	blocks := []string{"a", "价7", "Q"}
	for _, c := range []struct {
		from int
		want []string
	}{{0, blocks}, {1, blocks[1:]}, {2, blocks[1:]}, {5, blocks[2:]}, {6, nil}, {99, nil}} {
		if got := SeenChunks(blocks, c.from); !slices.Equal(got, c.want) {
			t.Fatal(c, got)
		}
	}
}
