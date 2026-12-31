package settings

import (
	"strconv"
	"testing"
)

func TestDeep281Index(t *testing.T) {
	for _, key := range []string{"+1", "01", "", "-1", "2", "1.0", "90000000000000000000000"} {
		if _, ok := arrayIndex(key, 1, true); ok {
			t.Fatal("错误的下标", key)
		}
	}
	for _, v := range []struct {
		key          string
		append, want bool
	}{{"0", false, true}, {"1", true, true}, {"1", false, false}} {
		i, ok := arrayIndex(v.key, 1, v.append)
		if ok != v.want || ok && strconv.Itoa(i) != v.key {
			t.Fatal("追加规则", v.key)
		}
	}
}
