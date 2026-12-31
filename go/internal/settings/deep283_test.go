package settings

import (
	"testing"
)

func TestDeep283Strip(t *testing.T) {
	f := load(t)
	raw := Fields{"page": Fields{"accent": "red", "host": "closed"}, "tags": Fields{}, "unknown": false}
	eq(t, Strip(f.Schema, raw), Fields{"page": Fields{"host": "closed"}, "unknown": false})
	eq(t, raw["page"].(Fields)["accent"], "red")
}
