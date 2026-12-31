package project

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestDeep26Budgets(t *testing.T) {
	text := "\ufeff跳过\r\n一二三四\r\nabcde\nmore\n"
	src := iotest.OneByteReader(strings.NewReader(text))
	got, err := BuildWindow(t.Context(), src, "demo", 2, 3, 4, 48)
	if err != nil {
		t.Fatal(err)
	}
	want := "<path>demo</path>\n<type>file</type>\n<content>\n2: 一二三四\n3: abcd... (line truncated to 4 chars)\n\n(Output capped. Showing lines 2-3. Use offset=4 to continue.)\n</content>"
	if got.Text("demo") != want {
		t.Fatalf("UTF-8 预算恰好用完，下一页从第 4 行开始。实际输出 %q", got.Text("demo"))
	}
	for _, tc := range []struct {
		raw, body string
		limit     int
	}{
		{"a\nb\nc", "1: a\n2: b\n\n(Showing lines 1-2 of 3. Use offset=3 to continue.)", 2},
		{"", "(End of file - total 0 lines)", 1},
		{"\r\n", "1: \n\n(End of file - total 1 lines)", 2},
		{"a\rz\r", "1: a\rz\n\n(End of file - total 1 lines)", 2},
		{"😀abc", "1: 😀ab... (line truncated to 4 chars)\n\n(End of file - total 1 lines)", 1},
	} {
		w, err := BuildWindow(t.Context(), strings.NewReader(tc.raw), "demo", 1, tc.limit, 4, 96)
		if err != nil || w.Text("demo") != envelope("demo", tc.body) {
			t.Fatalf("行尾或续读判断出错 %v, %q", err, w.Text("demo"))
		}
	}
}

func TestWindowValidationContinuesAfterOutputIsFull(t *testing.T) {
	for _, r := range []io.Reader{
		strings.NewReader("ok\n" + strings.Repeat("a", 100000) + "\xff"),
		strings.NewReader("ok\n\x00"),
		io.MultiReader(strings.NewReader("ok\n"), iotest.ErrReader(io.ErrUnexpectedEOF)),
	} {
		_, err := BuildWindow(t.Context(), r, "demo", 1, 1, 8, 8)
		var p filesystemError
		if !errors.Is(err, io.ErrUnexpectedEOF) && (!errors.As(err, &p) || p.code != "FS_NOT_TEXT") {
			t.Fatal("读完所需窗口后仍要检查文件尾部", err)
		}
	}
}
