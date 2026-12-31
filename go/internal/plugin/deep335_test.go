package plugin

import (
	"testing"
)

func TestDeep335Name(t *testing.T) {
	m := demoManager(t).manager
	for _, tc := range [][3]string{{"install", "../fruit", ""}, {"install", "@shop/fruit@1.0.0", "@shop/fruit"}, {"plugin", "include:unknown", ""}, {"plugin", "include:managed", "include:managed"}} {
		name, version := m.identity(tc[0], tc[1])
		if tc[2] == "" {
			if name != nil {
				t.Fatal("不应泄露未确认的目标")
			}
		} else if name == nil || *name != tc[2] {
			t.Fatal("丢失可公开的名称")
		}
		same(t, version, "")
	}
}
