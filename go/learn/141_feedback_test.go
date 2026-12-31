package learn

import (
	"testing"
)

func Test141Feedback(t *testing.T) {
	if _, ok := FeedbackEntry(false, " \n ", ""); ok {
		t.Fatal("缺少命令正文")
	}
	if v, ok := FeedbackEntry(true, "\t", ""); !ok || v == nil || len(v) != 0 {
		t.Fatal(v, ok)
	}
	if v, ok := FeedbackEntry(false, " 42 ", "other"); !ok || len(v) != 1 || v["text"] != "42" {
		t.Fatal(v, ok)
	}
	if v, ok := FeedbackEntry(true, "", "other"); !ok || v["category"] != "other" {
		t.Fatal(v, ok)
	}
}
