package headless

import (
	"testing"
)

func TestDeep373JSON(t *testing.T) {
	if !JSONRequested([]string{"--bad", "--json"}) || JSONRequested([]string{"--", "--json"}) {
		t.Error("双横线决定选项边界")
	}
	for k := range optionNames {
		if JSONRequested([]string{k, "--json"}) || !JSONRequested([]string{k + "=stock", "--json"}) {
			t.Error(k)
		}
	}
}
