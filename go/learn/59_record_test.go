package learn

import "testing"

func Test59DecodeHit(t *testing.T) {
	const head = `{"type":"match","data":{"path":{"text":"p.go"},"line_number":2,"lines":`
	for _, tc := range []struct{ raw, status, text string }{
		{`{"type":"begin"}`, "skip", ""}, {`{"type":"summary"}`, "skip", ""},
		{head + `{"text":"  return q + 7\r\n"}}}`, "keep", "  return q + 7"},
		{head + `{"text":""}}}`, "keep", ""},
		{head + `{"bytes":"//8="}}}`, "keep", "(line is not valid UTF-8)"},
		{head + `{}}}`, "invalid", ""}, {head, "invalid", ""},
	} {
		hit, verdict := DecodeHit(tc.raw)
		t.Logf("%s → %s %+v", tc.raw, verdict, hit)
		if verdict != tc.status || hit.Text != tc.text || verdict == "keep" && (hit.Number != 2 || hit.Path != "p.go") {
			t.Errorf("want %s %q", tc.status, tc.text)
		}
	}
}
