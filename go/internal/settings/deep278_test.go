package settings

import (
	"testing"
)

func TestDeep278Default(t *testing.T) {
	f := load(t)
	node := f.Schema.Dict["tray"]
	scrubDefaults(node)
	eq(t, node.Meta, Fields{"default": []Fields{{"name": "box"}}})
	leaf := &Schema{Type: "string", Meta: Fields{"role": "secret", "required": true, "default": "ribbon", "volatile": true}}
	scrubDefaults(leaf)
	eq(t, leaf.Meta, Fields{"role": "secret"})
}
