package mcp

import "testing"

func TestDeep430FinishAlreadySent(t *testing.T) {
	shop := &server{cfg: Config{Name: "shop", Timeout: 1000}}
	printer := &labelPrinter{}
	c := &client{wire: printer}
	old, next := labelListing(c), labelListing(c)
	shop.publish(old)
	printer.onFirstPrint = func() { shop.publish(next) }
	got := shop.send(t.Context(), old, old.tools["label"], fields{}, true)
	if got.Code != "" || got.Text != "label #1" || printer.prints.Load() != 1 || shop.snapshot() != next {
		t.Fatalf("a successful call must not be lost or replayed on republication: %q %s", got.Text, got.Code)
	}
}
