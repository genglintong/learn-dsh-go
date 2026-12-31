package credentials

import (
	"slices"
	"testing"
)

func TestDeep210Records(t *testing.T) {
	s := NewStore()
	var seen []Key
	s.Subscribe(func(k Key) {
		seen = append(seen, k)
		if k == basket {
			if _, ok := s.Read(k); !ok {
				t.Fatal("通知必须在提交之后")
			}
			if err := s.Set("shop/tax", grant(2)); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err := s.Set(basket, grant(1)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seen, []Key{basket, "shop/tax"}) {
		t.Fatal("写入与再入通知次序")
	}
	if err := s.Modify(basket, func(v *Record) (*Record, error) { v.Payload[0] = '!'; return nil, nil }); err != nil {
		t.Fatal(err)
	}
	r, _ := s.Read(basket)
	if string(r.Payload) != string(grant(1).Payload) || len(seen) != 2 {
		t.Fatal("空修改不得发布")
	}
	if s.Set(basket, Record{Kind: Grant}) == nil {
		t.Fatal("缺载荷")
	}
}
