package sessionquery

import (
	"testing"
)

func TestDeep128Excerpt(t *testing.T) {
	s := "青🍎红" + startMark + "绿" + endMark + "蓝紫"
	for width, want := range map[int]string{1: "…", 2: "…绿", 5: "…红绿蓝…", 6: "青🍎红绿蓝紫"} {
		if got := Snippet(s, width); got != want {
			t.Fatalf("width=%d got %q", width, got)
		}
	}
	if Snippet(" a \t b\n"+startMark+"c"+endMark, 9) != "a b c" {
		t.Fatal("spaces")
	}
}
