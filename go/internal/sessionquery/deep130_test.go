package sessionquery

import (
	"testing"
)

func TestDeep130Page(t *testing.T) {
	db := &Index{}
	cursor := db.cursor("alpha", 8, 2)
	n, err := db.pageOffset(cursor, "alpha", 8)
	if n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if _, err = db.pageOffset(cursor, "alpha", 9); err != Failure("STALE_CURSOR") {
		t.Fatal("data changed")
	}
	for _, pair := range [][2]string{{cursor, "beta"}, {"", "alpha"}, {"short", "alpha"}} {
		if _, err = db.pageOffset(pair[0], pair[1], 9); err != Failure("INVALID_CURSOR") {
			t.Fatal("request changed")
		}
	}
	other := &Index{}
	other.secret[0] = 1
	if _, err = other.pageOffset(cursor, "alpha", 8); err != Failure("INVALID_CURSOR") {
		t.Fatal("foreign service")
	}
}
