package learn

import (
	"testing"
)

func Test211Admission(t *testing.T) {
	methods := []string{"manual", "host"}
	if AcceptFlow(nil, "", false) != "missing" || AcceptFlow(methods, "", false) != "manual" || AcceptFlow(methods, "host", false) != "host" {
		t.Fatal("读可用方法")
	}
	if AcceptFlow(methods, "other", true) != "unknown" || AcceptFlow(methods, "host", true) != "busy" {
		t.Fatal("先检查方法再检查运行名额")
	}
}
