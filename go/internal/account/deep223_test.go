package account

import (
	"dsh-lesson/internal/credentials"
	"testing"
)

func TestDeep223Device(t *testing.T) {
	store := credentials.NewStore()
	defer store.Close()
	s := &Service{store: store}
	ids := make(chan string, 12)
	for range cap(ids) {
		go func() { value, _ := s.device(); ids <- value }()
	}
	initial := <-ids
	if !validDevice(initial) {
		t.Fatal("首次创建")
	}
	for i := 1; i < cap(ids); i++ {
		if <-ids != initial {
			t.Fatal("并发请求应共用一次创建")
		}
	}
	if e := store.Set(deviceKey, credentials.Record{Kind: credentials.Grant, Payload: []byte("{}")}); e != nil {
		t.Fatal("设置损坏记录")
	}
	if _, e := s.device(); e != ErrStorage {
		t.Fatal("不能覆盖已有坏记录")
	}
}
