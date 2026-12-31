package discovery

import (
	"context"
	"crypto/rand"
	"sync/atomic"
	"testing"
)

func TestDeep253Offer(t *testing.T) {
	cfg, _ := ParseOfficial(map[string]any{"maxTokens": 2048, "modelsMaxAgeMs": 60000})
	for _, tc := range []struct {
		signed, offline bool
		count, reads    int
	}{{false, false, 0, 0}, {true, true, 2, 1}, {true, false, 0, 1}} {
		var reads atomic.Int32
		key := ""
		if tc.signed {
			key = rand.Text()
		}
		p, err := NewOfficial(PublicBase, cfg, key, Dependencies{Load: func(context.Context, string, Headers) (*Listing, error) {
			reads.Add(1)
			if tc.offline {
				return nil, ErrStatus
			}
			return &Listing{}, nil
		}})
		if err != nil {
			t.Fatal("创建失败")
		}
		rows, e := p.Directory(t.Context())
		p.Close()
		if e != nil || rows == nil || len(rows) != tc.count || int(reads.Load()) != tc.reads {
			t.Fatal("未授权、离线与空表没有分开")
		}
		if tc.count == 2 && (rows[0]["provider"] != OfficialProvider || rows[0]["defaultMaxTokens"] != int64(2048)) {
			t.Fatal("目录字段错误")
		}
	}
}
