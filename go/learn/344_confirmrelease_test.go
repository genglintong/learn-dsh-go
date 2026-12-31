package learn

import (
	"testing"
)

func Test344Identity(t *testing.T) {
	for _, q := range []struct {
		n, v string
		b    bool
		want string
	}{{"pear", "2", false, "身份不符"}, {"apple", "1", true, "身份不符"}, {"apple", "2", false, "普通依赖"}, {"apple", "2", true, "继续检查"}} {
		if ExpectedRelease("apple", "2", q.n, q.v, q.b) != q.want {
			t.Fatal(q.want)
		}
	}
}
