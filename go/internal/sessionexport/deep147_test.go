package sessionexport

import (
	"net/url"
	"testing"
)

func TestDeep147Select(t *testing.T) {
	values := url.Values{"sessionId": {"a", "b"}, "includeDescendants": {"true"}}
	if s, ok := Select(ArchivePath, values); !ok || s.ID != "b" || !s.Archive || !s.Descendants {
		t.Fatal(s, ok)
	}
	if s, ok := Select(MarkdownPath, values); !ok || s.ID != "a" || s.Archive || s.Descendants {
		t.Fatal(s, ok)
	}
	for _, raw := range []string{"", "sessionId=../a", "sessionId=a&includeDescendants=0", "sessionId=a&includeDescendants="} {
		v, _ := url.ParseQuery(raw)
		if _, ok := Select(ArchivePath, v); ok {
			t.Fatal(raw)
		}
	}
	if Filename("case/🍎") != "dsh-session-case___.zip" {
		t.Fatal("unsafe filename")
	}
}
