package learn

import (
	"slices"
	"testing"
)

func Test34TwoQueues(t *testing.T) {
	claimed := []string{"a", "b", "c", "d"}
	prefix := ReturnClaims(claimed, []string{"c", "later"}, []string{"a"})
	if !slices.Equal(prefix, []string{"b", "d"}) {
		t.Fatalf("还需归还 b d，得到 %v", prefix)
	}
	prefix[0] = "x"
	if claimed[1] != "b" {
		t.Fatal("归还记录不能改动原输入")
	}
}

func Test34Twice(t *testing.T) {
	claimed := []string{"part-one", "part-two"}
	waiting := []string{"other"}
	prefix := ReturnClaims(claimed, waiting, nil)
	all := append(prefix, waiting...)
	if !slices.Equal(all, []string{"part-one", "part-two", "other"}) {
		t.Fatalf("应按认领顺序排在前面，得到 %v", all)
	}
	if len(ReturnClaims(claimed, all, nil)) != 0 {
		t.Fatal("修复日志中已经归还过一次")
	}
}
