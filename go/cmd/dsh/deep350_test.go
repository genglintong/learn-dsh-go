package main

import (
	"dsh-lesson/harness"
	"strings"
	"testing"
)

func TestDeep350Ticket(t *testing.T) {
	for _, x := range []struct {
		from harness.Code
		want string
	}{{"APPROVAL_REJECTED", "REJECTED"}, {"APPROVAL_CANCELLED", "CANCELLED"}, {"APPROVAL_UNAVAILABLE", "UNAVAILABLE"}} {
		answer := pluginDenial(x.from)
		if answer.ErrorName != "SandboxEscalationError" || string(answer.Code) != "SANDBOX_ESCALATION_"+x.want || !answer.OmitErrorReason || !strings.Contains(answer.Text, "danger-full-access") {
			t.Fatal("审批没有授予访问", x.want)
		}
	}
	reason := pluginReason(map[string]any{"action": "install_bundle", "target": "../private.tgz", "registry": "https://example.invalid", "extra": "private"})
	if strings.Contains(reason, "private") || strings.Contains(reason, "example.invalid") || !strings.Contains(reason, "install_bundle") {
		t.Fatal("审批摘要应只列必要信息")
	}
}
