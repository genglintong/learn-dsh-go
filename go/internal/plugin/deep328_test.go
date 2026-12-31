package plugin

import (
	"testing"
)

func TestDeep328Compatibility(t *testing.T) {
	p := Fields{"name": "stock", "version": "2.1.0", "engines": Fields{"dsh": "^0.2.0"}, "peerDependencies": Fields{"@deepseek-ai/dsh": "^4", "other": "0"}}
	matched, e := EvaluateCompatibility(p, nil, RuntimeVersion)
	must(t, e)
	if matched != nil {
		t.Fatal("满足显式引擎要求")
	}
	delete(p, "engines")
	issue, e := EvaluateCompatibility(p, map[string][]string{"stock@2.1.0": {RuntimeVersion}}, RuntimeVersion)
	must(t, e)
	same(t, issue, &Compatibility{"stock", "2.1.0", RuntimeVersion, map[string]string{"@deepseek-ai/dsh": "^4"}, true})
}
