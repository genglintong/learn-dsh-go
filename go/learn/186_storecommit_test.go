package learn

import (
	"errors"
	"testing"
)

func Test186DurableFirst(t *testing.T) {
	writes := 0
	bad := func(price int) error {
		writes++
		if price != 8 {
			t.Fatal("候选价")
		}
		return errors.New("空间不足")
	}
	if n, send := CommitPrice(7, 8, bad); n != 7 || send || writes != 1 {
		t.Fatal(n, send, writes)
	}
	if n, send := CommitPrice(7, 9, func(int) error { writes++; return nil }); n != 9 || !send || writes != 2 {
		t.Fatal(n, send, writes)
	}
}
