package learn

import (
	"slices"
	"testing"
)

func Test356Toggle(t *testing.T) {
	for _, c := range []struct {
		a, b string
		on   bool
		want []string
	}{
		{"one", "one", true, nil}, {"one", "one", false, []string{"stop one"}},
		{"", "two", true, []string{"start two"}}, {"one", "two", true, []string{"stop one", "start two"}},
		{"", "two", false, nil},
	} {
		if got := LiveTransition(c.a, c.b, c.on); !slices.Equal(got, c.want) {
			t.Errorf("%+v got %v", c, got)
		}
	}
}
