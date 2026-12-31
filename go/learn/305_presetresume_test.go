package learn

import (
	"testing"
)

func Test305Resume(t *testing.T) {
	for _, v := range []struct {
		initial string
		rows    []string
		want    string
	}{{"store", nil, "store"}, {"", nil, "gift"}, {"store", []string{"gift", "fruit"}, "fruit"}} {
		if id, err := RecoverPreset(v.initial, "gift", v.rows); err != nil || id != v.want {
			t.Fatal("恢复顺序", id)
		}
	}
	if _, err := RecoverPreset("store", "gift", []string{"", "fruit"}); err == nil {
		t.Fatal("损坏不能当缺省")
	}
}
