package learn

import (
	"testing"
)

func Test288Legacy(t *testing.T) {
	if LegacySection("shell", true, false) != "pwsh-sandbox" || LegacySection("shell", false, false) != "bash-sandbox" {
		t.Fatal("终端按宿主区分")
	}
	if LegacySection("ui-onboarding", false, false) != "ui-settings-general" || LegacySection("ui-developer-tools", false, false) != "ui-settings" {
		t.Fatal("界面的两处改名")
	}
	if LegacySection("probe", true, false) != "probe" || LegacySection("probe", true, true) != "" {
		t.Fatal("普通名称照搬，已经认领则不再执行")
	}
}
