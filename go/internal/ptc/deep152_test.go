package ptc

import (
	"testing"
)

func TestDeep152Config(t *testing.T) {
	c := Default()
	if !c.Valid() {
		t.Fatal("default")
	}
	c.Registry = true
	c.Runtime = true
	if c.Valid() {
		t.Fatal("two roots active")
	}
	c.NativeDisabled = true
	if !c.Valid() {
		t.Fatal("no PTC")
	}
	c.Runtime = false
	if c.Valid() {
		t.Fatal("no runtime")
	}
	c.Runtime = true
	c.ScriptPersistent = true
	if c.Valid() {
		t.Fatal("wrong mode")
	}
	c.Mode = "vm-script"
	if !c.Valid() {
		t.Fatal("script")
	}
	c.MaxTimeoutMS = c.TimeoutMS - 1
	if !c.Valid() {
		t.Fatal("the smaller deployment cap wins")
	}
	c.MaxTimeoutMS = 0
	if c.Valid() {
		t.Fatal("zero budget")
	}
}
