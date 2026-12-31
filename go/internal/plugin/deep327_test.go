package plugin

import (
	"testing"
)

func TestDeep327Ranges(t *testing.T) {
	for i, row := range compatInput(t).Range {
		if Satisfies(text(row[0]), text(row[1])) != row[2] {
			t.Fatalf("范围第 %d 项", i+1)
		}
	}
}
