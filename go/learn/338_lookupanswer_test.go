package learn

import (
	"testing"
)

func Test338Answer(t *testing.T) {
	v, ok := LastAnswer([]string{"2.0.0", "1.0.0"})
	if !ok || v != "1.0.0" {
		t.Fatal("保留发布端的顺序")
	}
	for _, x := range [][]string{nil, {"2.0.0", ""}} {
		if _, ok := LastAnswer(x); ok {
			t.Fatal("尾项不可用")
		}
	}
}
