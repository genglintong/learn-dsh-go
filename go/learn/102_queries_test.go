package learn

import (
	"slices"
	"testing"
)

func Test102Queries(t *testing.T) {
	for _, tt := range []struct {
		raw   []string
		limit int
		want  []string
	}{
		{[]string{"铅笔", "尺子", "铅笔"}, 3, []string{"铅笔", "尺子"}},
		{[]string{"铅笔", "铅笔", "铅笔"}, 2, nil},
		{[]string{"铅笔", " "}, 2, nil}, {nil, 1, nil},
		{[]string{" A ", "A"}, 2, []string{" A ", "A"}},
	} {
		got, ok := PrepareQueries(tt.raw, tt.limit)
		if ok != (tt.want != nil) || !slices.Equal(got, tt.want) {
			t.Errorf("输入 %q，得到 %q，可发出 %v，希望 %q", tt.raw, got, ok, tt.want)
		}
	}
}
