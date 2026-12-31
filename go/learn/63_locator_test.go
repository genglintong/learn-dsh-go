package learn

import "testing"

func Test63SuggestedName(t *testing.T) {
	for _, pair := range [][2]string{
		{"grep-results.txt", "grep-results.txt"}, {"", "~"}, {".", "~002E"}, {"..", "~002E~002E"},
		{"A/B", "A~002FB"}, {"A~002FB", "A~007E002FB"}, {"a\\b", "a~005Cb"}, {"图😀", "~56FE~D83D~DE00"},
	} {
		got := SuggestedName(pair[0])
		t.Logf("%q → %q", pair[0], got)
		if got != pair[1] {
			t.Errorf("want %q", pair[1])
		}
	}
}
