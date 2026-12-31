package plugin

import (
	"testing"
)

func TestDeep331Grant(t *testing.T) {
	d := t.TempDir()
	adjust := func(v string, on, risk bool) error {
		return SetVersionExemption(t.Context(), d, "fruit@1.0.0", v, on, risk)
	}
	same(t, adjust(RuntimeVersion, true, false), ErrExemption)
	same(t, adjust("2.0.0", true, true), ErrExemption)
	for range 2 {
		must(t, adjust(RuntimeVersion, true, true))
	}
	same(t, ReadCompatibility(d).Exemptions, map[string][]string{"fruit@1.0.0": {RuntimeVersion}})
	must(t, adjust(RuntimeVersion, false, false))
	same(t, len(ReadCompatibility(d).Exemptions), 0)
}
