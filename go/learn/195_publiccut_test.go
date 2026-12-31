package learn

import (
	"testing"
)

func Test195Public(t *testing.T) {
	rows := []ListingCell{{-1, false, true}, {0, true, false}, {3, true, true}, {1, true, true}}
	if seq, ok := VisibleCut(rows); !ok || seq != 1 {
		t.Fatal("按可见且有效的两行取较小值")
	}
	if _, ok := VisibleCut(rows[:2]); ok {
		t.Fatal("没有可见值")
	}
	if seq, ok := VisibleCut([]ListingCell{{-1, true, true}}); !ok || seq != -1 {
		t.Fatal("尚未消费事件的已知初值")
	}
}
