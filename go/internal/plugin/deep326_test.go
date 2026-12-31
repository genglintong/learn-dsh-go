package plugin

import (
	"testing"
)

func TestDeep326Platform(t *testing.T) {
	for _, rule := range compatInput(t).Platform {
		h := HostPlatform{text(rule[0]), rule[2] == true}
		expect := map[string]error{"ok": nil, "unsupported": ErrPlatform, "invalid": ErrManifest}
		same(t, h.Check(rule[1]), expect[text(rule[3])])
	}
}
