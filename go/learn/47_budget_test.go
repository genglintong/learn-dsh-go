package learn

import (
	"fmt"
	"testing"
	"unicode/utf8"
)

func Test47UTF8Budget(t *testing.T) {
	frame := func(s string) string { return fmt.Sprintf("[%d]%s", len(s), s) }
	for _, tc := range []struct {
		cap  int
		want string
		ok   bool
	}{
		{2, "", false}, {3, "", true}, {5, "", true}, {6, "甲", true}, {7, "甲a", true}, {10, "甲a", true}, {11, "甲a😀", true}, {13, "甲a😀", true}, {15, "甲a😀乙", true},
	} {
		got, ok := FitRule("甲a😀乙", tc.cap, frame)
		if ok != tc.ok || got != tc.want || !utf8.ValidString(got) {
			t.Fatalf("上限 %d，得到 %q %t，想要 %q %t", tc.cap, got, ok, tc.want, tc.ok)
		}
		t.Logf("上限 %d，正文 %q，可以成帧 %t", tc.cap, got, ok)
	}
}
