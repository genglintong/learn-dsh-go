package hmr

import (
	"testing"
)

func TestDeep365Links(t *testing.T) {
	deps := Graph{"a": {"b", "x", "external", "node:fs", "/node_modules/unused"}, "b": {"c"}, "c": {"a"}, "x": {"y"}, "y": {"x"}, "external": {"a"}}
	accept, decline := AnalyzeChanges([]string{"a"}, []string{"external"}, deps)
	same(t, accept, Set{"a": true, "b": true, "c": true})
	same(t, decline, Set{"x": true, "y": true, "external": true})
}
