package learn

import (
	"testing"
)

func Test330Partial(t *testing.T) {
	if n, w := RecordHealth(true, []bool{true, false, true}); n != 2 || w {
		t.Fatal("保留合格记录，不能覆盖坏项")
	}
	if n, w := RecordHealth(false, nil); n != 0 || w {
		t.Fatal("读失败不能写")
	}
	if n, w := RecordHealth(true, nil); n != 0 || !w {
		t.Fatal("确定没有旧记录时可以建立文件")
	}
}
