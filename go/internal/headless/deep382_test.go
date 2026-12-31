package headless

import (
	"testing"
)

func TestDeep382Arguments(t *testing.T) {
	TestHeadlessCallAndResult(t)
	if arguments("null") != nil || arguments("true") != true {
		t.Error("解析 JSON 标量")
	}
}
