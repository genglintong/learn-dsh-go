package workflow

import (
	"testing"
)

func TestDeep170Lane(t *testing.T) {
	r := order(t, Default(), `return pipeline(["price","qty"],k=>agent(k),(v,k)=>k==="qty"?v*2:v)`)
	first, e := r.advance(nil)
	if e != nil || first.Final != nil || len(first.Requests) != 2 {
		t.Fatal(e, first)
	}
	next, e := r.advance(&answer{Seq: 2, Value: 3})
	if e != nil || next.Final != nil || len(next.Requests) != 0 {
		t.Fatal(e, next)
	}
	last, e := r.advance(&answer{Seq: 1, Value: 7})
	if e != nil || last.Final == nil || last.Final.Rendered != "[\n  7,\n  6\n]" {
		t.Fatal(e, last.Final)
	}
}
