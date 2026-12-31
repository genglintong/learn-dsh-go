package learn

import (
	"maps"
	"testing"
)

func Test280Merge(t *testing.T) {
	base := map[string]string{"accent": "蓝", "score": "4"}
	current := map[string]string{"accent": "绿", "score": "6"}
	patch := map[string]string{"score": "7"}
	if got := MergeSetting(base, current, patch, false); got["accent"] != "绿" || got["score"] != "7" {
		t.Fatal("更新只改提交的键")
	}
	if got := MergeSetting(base, current, patch, true); got["accent"] != "蓝" || got["score"] != "7" {
		t.Fatal("替换从继承层开始")
	}
	if current["score"] != "6" || base["score"] != "4" {
		t.Fatal("不能改动原始层")
	}
	if !maps.Equal(MergeSetting(base, current, nil, true), base) {
		t.Fatal("空替换回到继承层")
	}
}
