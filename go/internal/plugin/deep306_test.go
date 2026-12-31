package plugin

import (
	"testing"
)

func TestDeep306Continue(t *testing.T) {
	s := "🥝 @[货\\]架](dsh-plugin:fruit) @[错](dsh-plugin:Bad) @[包](dsh-plugin:box)"
	a, ok := NextPluginMention(s, 0)
	same(t, ok, true)
	same(t, a.Start, 3)
	same(t, a.Label, "货]架")
	b, ok := NextPluginMention(s, a.End)
	same(t, ok, true)
	same(t, b.PackageName, "box")
	same(t, b.End, units(s))
	_, ok = NextPluginMention(s, b.End)
	same(t, ok, false)
}
