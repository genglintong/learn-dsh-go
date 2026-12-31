package settings

import (
	"runtime"
	"testing"
)

func TestDeep288Legacy(t *testing.T) {
	eq(t, sectionName("ui-developer-tools"), "ui-settings")
	eq(t, sectionName("ui-onboarding"), "ui-settings-general")
	eq(t, sectionName("probe"), "probe")
	expected := "bash-sandbox"
	if runtime.GOOS == "windows" {
		expected = "pwsh-sandbox"
	}
	eq(t, sectionName("shell"), expected)
}
