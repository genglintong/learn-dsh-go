package learn

import "testing"

func Test428LiveClassifier(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	broken := func() bool { panic("classifier failed") }
	calls := 0
	classify := func() bool { calls++; return true }
	if ClassifyOffer(no, classify) != "exclusive" || calls != 0 {
		t.Fatal("已下架的分类器不能被调用")
	}
	if ClassifyOffer(yes, classify) != "parallel" || calls != 1 {
		t.Fatal("明确安全的当前定义可以并行")
	}
	for _, pair := range [][2]func() bool{{nil, yes}, {yes, nil}, {yes, no}, {yes, broken}, {broken, yes}} {
		if ClassifyOffer(pair[0], pair[1]) != "exclusive" {
			t.Fatal("不确定时留给独占调度")
		}
	}
}
