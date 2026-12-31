package plugin

import (
	"context"
	"strings"
	"testing"
)

func TestDeep308Budget(t *testing.T) {
	root, r := orchard(t)
	input := []Fields{notice(fixture(t).Mention)}
	out, e := ExpandPluginReferences(t.Context(), root, input, r)
	must(t, e)
	same(t, len(out), 2)
	body, plugins := decodeNotice(t, out[1])
	same(t, len(plugins), 2)
	same(t, plugins[1]["rowCount"], float64(15))
	same(t, len(plugins[1]["rows"].([]any)), 12)
	if strings.Contains(body, root) {
		t.Fatal("不公开本机目录")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, e = ExpandPluginReferences(ctx, root, input, r)
	same(t, e, context.Canceled)
}
