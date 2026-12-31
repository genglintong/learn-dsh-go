package learn

import (
	"slices"
	"testing"
)

func Test83CompleteChunks(t *testing.T) {
	for _, v := range []struct {
		in    []string
		limit int
		want  []string
		lost  bool
	}{
		{[]string{"0123456789", "ABCDEF"}, 8, []string{"ABCDEF"}, true},
		{[]string{"123456789甲乙丙"}, 8, []string{"乙丙"}, true},
		{[]string{"甲", "乙"}, 6, []string{"甲", "乙"}, false},
		{[]string{"甲"}, 2, nil, true}, {[]string{"ab", "c", "d"}, 2, []string{"c", "d"}, true}, {nil, 0, nil, false},
	} {
		before := slices.Clone(v.in)
		got, lost := KeepOutput(v.in, v.limit)
		if !slices.Equal(v.in, before) || !slices.Equal(got, v.want) || lost != v.lost {
			t.Errorf("%q 在 %d 字节下应剩 %q，丢失 %t，得到 %q %t", before, v.limit, v.want, v.lost, got, lost)
		}
	}
}
