package learn

import (
	"testing"
)

func Test208Origin(t *testing.T) {
	a := DeploymentSite{"https", "shop", 0, false}
	if !SameSite(a, DeploymentSite{"https", "shop", 443, false}) {
		t.Fatal("默认端口等价")
	}
	for _, b := range []DeploymentSite{{"https", "shop", 8443, false}, {"http", "shop", 443, false}, {"https", "other", 0, false}, {"https", "shop", 443, true}} {
		if SameSite(a, b) {
			t.Fatal("目标地址不同", b)
		}
	}
}
