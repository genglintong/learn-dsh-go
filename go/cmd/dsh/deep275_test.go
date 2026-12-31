package main

import (
	"dsh-lesson/internal/profile"
	"testing"
)

func TestDeep275Summary(t *testing.T) {
	r := modelLab(t)
	s := sdkSession{runtime: r}
	binding, err := r.makeChoice(profile.Selection{Provider: r.provider, Model: "tea"}, true)
	if err != nil {
		t.Fatal("新选择无效")
	}
	s.choice.Store(binding)
	previous := sdkSurface{provider: "deepseek-account", model: "shop"}
	route, err := s.summaryRoute(previous)
	if err != nil || route.provider != previous.provider || route.id != "shop" || route.owner == nil || route.owner == r || route.owner.account == nil || route.model == nil {
		t.Fatal("必须用曾经回答的账户路由总结旧内容")
	}
	fallback, err := s.summaryRoute(sdkSurface{})
	if err != nil || fallback.id != "tea" || fallback.owner != r {
		t.Fatal("没有已回答的历史时才用新的选择")
	}
	s.requests.header = &sdkRequestHeader{Config: sdkCallConfig{Provider: r.provider, Model: "shop"}}
	prior, err := s.summaryRoute(sdkSurface{})
	if err != nil || prior.id != "shop" || prior.owner != r {
		t.Fatal("没有回答时应优先使用最近请求头")
	}
	if s.activeModel() != "tea" || s.routeOwner() != r {
		t.Fatal("摘要不应该改写下一次请求的路由")
	}
}
