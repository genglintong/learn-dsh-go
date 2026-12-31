package preset

import (
	"testing"
)

func TestDeep292Display(t *testing.T) {
	translate := func(s string) string { return "本地/" + s }
	name, desc := Display(Metadata{ID: "minimal"}, translate)
	same(t, name, "本地/presetMinimalName")
	same(t, desc, "本地/presetMinimalDescription")
	name, desc = Display(Metadata{ID: "minimal", Name: "盘点", Description: "查库存"}, translate)
	same(t, name, "盘点")
	same(t, desc, "查库存")
	name, _ = Display(Metadata{ID: "store"}, translate)
	same(t, name, "store")
}
