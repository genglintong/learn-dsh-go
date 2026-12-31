package learn

import (
	"slices"
	"testing"
)

func Test437JoinDeskInput(t *testing.T) {
	rows := []DeskPart{{"text", "1", ""}, {"text", "2", ""}, {"image", "label", ""}, {"resource_link", "file:///p", "price"}, {"text", "?", ""}}
	want := []DeskPart{{"text", "12", ""}, {"image", "label", ""}, {"text", "\n[resource_link name=\"price\" uri=\"file:///p\"]\n?", ""}}
	if got, ok := JoinDeskInput(rows, true); !ok || !slices.Equal(got, want) {
		t.Fatalf("内容顺序 %v", got)
	}
	for _, invalid := range [][]DeskPart{rows, append(rows, DeskPart{Kind: "audio"}), {{Kind: "text", Value: " "}}, nil} {
		if got, ok := JoinDeskInput(invalid, len(invalid) != len(rows)); ok || got != nil {
			t.Fatal("不能返回前半段")
		}
	}
}
