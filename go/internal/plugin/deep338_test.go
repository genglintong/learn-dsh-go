package plugin

import (
	"testing"
)

func TestDeep338Reply(t *testing.T) {
	for _, tc := range []struct{ raw, version string }{{`{"version":"1"}`, "1"}, {`[{"version":"2"},{"version":"1"}]`, "1"}, {`[{"version":"1"},null]`, ""}, {"[]", ""}, {"{", ""}} {
		r := registryReply{raw: []byte(tc.raw)}
		same(t, text(r.item()["version"]), tc.version)
	}
}
