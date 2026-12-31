package learn

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
)

func Test26Paging(t *testing.T) {
	lines := []string{"跳过", "一二三四", "abcd... (line truncated to 4 chars)", "more"}
	for _, tc := range []struct {
		limit, budget, size, count, next int
		capped                           bool
	}{
		{3, 48, 48, 2, 4, true}, {3, 47, 12, 1, 3, true}, {3, 11, 0, 0, 2, true},
		{1, 99, 12, 1, 3, false}, {3, 53, 53, 3, 0, false},
	} {
		p, err := ReadPage(lines, 2, tc.limit, tc.budget)
		if err != nil || !slices.Equal(p.Lines, lines[1:1+tc.count]) || p.First != 2 || p.Next != tc.next || p.Bytes != tc.size || p.Capped != tc.capped {
			t.Fatalf("预算 %d，期望正文 %d 字节，续读 %d，实际 %+v, %v", tc.budget, tc.size, tc.next, p, err)
		}
	}
	p, err := ReadPage([]string{"", "x"}, 1, 2, 2)
	if err != nil || p.Bytes != 2 || len(p.Lines) != 2 || p.Next != 0 {
		t.Fatal("空行也算一行，行间换行要占预算")
	}
	if p, err = ReadPage(nil, 1, 2, 2); err != nil || p.Next != 0 {
		t.Fatal("空文件第一页合法")
	}
	if _, err = ReadPage(lines, 5, 1, 10); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("越界不能假装空文件")
	}
	if _, err = ReadPage(lines, 0, 1, 10); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("文件行号从 1 开始")
	}
}
