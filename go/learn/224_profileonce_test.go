package learn

import (
	"testing"
)

func Test224Choice(t *testing.T) {
	if ContactChoice(true, true, true) != "mobile" || ContactChoice(false, true, true) != "alternate" || ContactChoice(false, false, true) != "email" || ContactChoice(false, false, false) != "none" {
		t.Fatal("按可用字段顺序选择")
	}
}
