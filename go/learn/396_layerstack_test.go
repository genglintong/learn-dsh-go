package learn

import (
	"slices"
	"testing"
)

func Test396StackPrice(t *testing.T) {
	local, global, free := 7, 9, 0
	if got := StackPrice(5, &local, &global, []int{9, 12, 9}, false); !slices.Equal(got, []int{5, 7, 9, 9, 12, 9}) {
		t.Error("覆盖只看顺序，不能把重复的价格去掉")
	}
	if got := StackPrice(5, &local, &global, nil, true); !slices.Equal(got, []int{5}) {
		t.Error("只看默认值时不进入用户层")
	}
	if got := StackPrice(5, nil, &free, nil, false); !slices.Equal(got, []int{5, 0}) {
		t.Error("缺席与零值是两种状态")
	}
}
