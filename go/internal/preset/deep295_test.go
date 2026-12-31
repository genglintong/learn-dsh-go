package preset

import (
	"testing"
)

func TestDeep295Isolation(t *testing.T) {
	closed := 0
	service := Module{Start: func(cfg, services Fields) (Contribution, error) {
		return Contribution{Services: Fields{"stock": 1}, Close: func() { closed++ }}, nil
	}}
	g := &generation{services: Fields{}}
	plain := entry{}
	local := entry{isolated: map[string]bool{"stock": true}}
	if g.start(service, plain) == "" || len(g.services) > 0 {
		t.Fatal("外泄服务")
	}
	if reason := g.start(service, local); reason != "" {
		t.Fatal("隔离服务可用", reason)
	}
	if g.start(service, local) == "" {
		t.Fatal("重复注册")
	}
	g.dispose()
	same(t, closed, 3)
}
