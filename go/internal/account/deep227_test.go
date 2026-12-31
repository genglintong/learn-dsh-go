package account

import (
	"dsh-lesson/internal/credentials"
	"encoding/json"
	"testing"
)

func TestDeep227Generation(t *testing.T) {
	s, e := Open(Config{})
	if e != nil {
		t.Fatal("open")
	}
	defer s.Close()
	put := func() snapshot {
		b, _ := json.Marshal(grant{1, randomString(), s.platform.config.PlatformOrigin})
		if s.store.Set(key, credentials.Record{Kind: credentials.Grant, Payload: b}) != nil {
			t.Fatal("install")
		}
		captured, e := s.capture()
		if e != nil {
			t.Fatal("capture")
		}
		return captured
	}
	old := put()
	now := put()
	for _, b := range []snapshot{old, {old.epoch, now.token}, {now.epoch, old.token}} {
		if _, matched, _ := s.matches(b.epoch, b.token); matched {
			t.Fatal("过期结果不能删除新登录")
		}
	}
	if _, matched, _ := s.matches(now.epoch, now.token); !matched {
		t.Fatal("当前令牌")
	}
	if _, matched, _ := s.matches(nil, ""); !matched {
		t.Fatal("主动退出")
	}
}
