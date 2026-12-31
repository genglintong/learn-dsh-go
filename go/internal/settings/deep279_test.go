package settings

import (
	"testing"
)

func TestDeep279Slots(t *testing.T) {
	f := load(t)
	for _, sample := range f.Redactions {
		value, slots := RedactSecrets(sample.Node, sample.Input)
		eq(t, value, sample.Output)
		eq(t, paths(slots), sample.Paths)
	}
}
