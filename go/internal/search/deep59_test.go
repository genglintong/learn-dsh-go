package search

import "testing"

func TestDeep59GrepRecord(t *testing.T) {
	const start = `{"type":"match","data":{"path":{"text":"a:1.go"},"line_number":9,"lines":`
	for _, tc := range []struct {
		raw, want, issue string
		keep             bool
	}{
		{`{"type":"begin"}`, "", "", false},
		{start + `{"text":"X中😀\r\n"}}}`, "X中😀", "", true},
		{start + `{"text":" X\r"}}}`, " X\r", "", true},
		{start + `{"text":""}}}`, "", "", true},
		{start + `{"bytes":"//8="}}}`, "(line is not valid UTF-8)", "", true},
		{start + `{}}}`, "", "a match record has neither line text nor bytes", false},
		{`{"type":"match","data":{"path":{"bytes":"AA=="}}}`, "", "a match record has no path text", false},
		{`{"type":"match","data":{"path":{"text":"p"}}}`, "", "a match record has no line number", false},
		{start, "", "a line is not JSON", false},
	} {
		m, keep, issue := parseMatch(tc.raw)
		t.Logf("keep=%v issue=%q path=%q line=%d text=%q", keep, issue, m.Path, m.Number, m.Text)
		if keep != tc.keep || issue != tc.issue || m.Text != tc.want || keep && (m.Path != "a:1.go" || m.Number != 9) {
			t.Errorf("不符合预期 %+v", tc)
		}
	}
	if Preview("X中😀", 6) != "X中 (line truncated)" {
		t.Fatal("字节边界错误")
	}
}
