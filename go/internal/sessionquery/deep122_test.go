package sessionquery

import (
	"testing"
)

func TestDeep122BrokenAncestor(t *testing.T) {
	child := func(id, parent string, born int) *Snapshot {
		return &Snapshot{Header: Object{"id": id, "parentSession": parent, "createdAt": born}}
	}
	c := Corpus{"math": child("math", "price", 9), "price": child("price", "lead", 4), "tax": child("tax", "price", 7)}
	v, err := c.trace("math")
	if err != nil || v["complete"] != false || v["unresolvedParentId"] != "lead" || len(v["ancestors"].([]Object)) != 1 {
		t.Fatal(v, err)
	}
	c["lead"] = child("lead", "", 1)
	v, err = c.trace("price")
	if err != nil || v["complete"] != true {
		t.Fatal(err)
	}
	desc := v["descendants"].([]Object)
	if len(desc) != 2 || object(object(desc[0]["session"])["header"])["id"] != "tax" {
		t.Fatal("children must be oldest first")
	}
	c["lead"].Header["parentSession"] = "math"
	if _, err = c.trace("math"); err != Failure("INVALID_LINEAGE") {
		t.Fatal(err)
	}
}
