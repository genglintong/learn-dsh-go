package main

import (
	"context"
	"testing"
)

func TestDeep25Interrupt(t *testing.T) {
	root, price := controlTreeFixture()
	stock := &sdkSession{id: "s1", runtime: root.runtime, child: &sdkChild{name: "stock", parent: root}}
	root.children.catalog[1].live = stock
	priceCtx, cancelPrice := context.WithCancel(t.Context())
	defer cancelPrice()
	stockCtx, cancelStock := context.WithCancel(t.Context())
	defer cancelStock()
	price.turnCancel, stock.turnCancel = cancelPrice, cancelStock
	stop := map[string]any{"agent": "price"}
	if got := stock.interruptAgent(t.Context(), stop); got.Code != "UNAUTHORIZED" || priceCtx.Err() != nil {
		t.Fatal("不能中断兄弟任务")
	}
	if got := price.interruptAgent(t.Context(), stop); got.Code != "UNAUTHORIZED" || priceCtx.Err() != nil {
		t.Fatal("不能中断自己")
	}
	if got := root.interruptAgent(t.Context(), stop); got.Code != "" || got.Text != "interrupt requested for agent price" || priceCtx.Err() == nil {
		t.Fatal("应只取消 price 的当前回合")
	}
	if stockCtx.Err() != nil || root.children.catalog[0].live != price {
		t.Fatal("请求者不拥有结算权")
	}
	root.children.catalog[0].live = nil
	if got := root.interruptAgent(t.Context(), stop); got.Code != "" || root.children.catalog[0].live != nil {
		t.Fatal("重复中断不能重新打开已经结束的孩子")
	}
}
