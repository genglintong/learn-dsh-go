package learn

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func Test41OrderedHints(t *testing.T) {
	stop := errors.New("disk full")
	for _, tc := range []struct {
		fail string
		want []string
	}{
		{"", []string{"a", "b", "c", "one+two", "three"}},
		{"a", nil},
		{"c", []string{"a", "b", "one+two"}},
		{"queue", []string{"a", "b", "c"}},
	} {
		hints := map[string][]string{"c": {"three"}, "a": {"one", "two"}}
		var seen []string
		err := PublishBatch([]string{"a", "b", "c"}, hints, func(id string) error {
			if id == "b" {
				hints["a"][0] = "changed"
			}
			if id == tc.fail {
				return stop
			}
			seen = append(seen, id)
			return nil
		}, func(blocks []string) error {
			if tc.fail == "queue" {
				return stop
			}
			seen = append(seen, strings.Join(blocks, "+"))
			return nil
		})
		if (tc.fail != "") != errors.Is(err, stop) || !slices.Equal(seen, tc.want) {
			t.Fatalf("失败点 %q，得到 %v 和 %v，应为 %v", tc.fail, seen, err, tc.want)
		}
	}
}
