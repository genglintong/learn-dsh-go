package learn

import (
	"testing"
)

func Test210Snapshot(t *testing.T) {
	original := map[string]string{"price": "low"}
	next := CopyFields(original)
	if next["price"] != "low" {
		t.Fatal("复制丢失")
	}
	next["price"] = "high"
	next["tax"] = "1"
	if len(original) != 1 || original["price"] != "low" {
		t.Fatal("调用者影响了已提交版本")
	}
}
