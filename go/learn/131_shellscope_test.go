package learn

import (
	"slices"
	"testing"
)

func Test131Arguments(t *testing.T) {
	const body = "Write-Output 'two words'\n$price=7"
	if got := ChoosePowerShell(true, body); !slices.Equal(got, []string{"-NoLogo", "-NoProfile"}) {
		t.Fatal(got)
	}
	if got := ChoosePowerShell(false, body); !slices.Equal(got, []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", body}) {
		t.Fatal(got)
	}
}
