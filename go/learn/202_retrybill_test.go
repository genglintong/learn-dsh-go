package learn

import (
	"testing"
)

func Test202Settled(t *testing.T) {
	if AccountSettlement(17, 7, 8, true, false) != 18 {
		t.Fatal("修订只补差值")
	}
	if AccountSettlement(17, 7, 8, true, true) != 25 {
		t.Fatal("重试已开启另一笔")
	}
	if AccountSettlement(17, 7, 8, false, false) != 25 {
		t.Fatal("另一个步骤单独收费")
	}
}
