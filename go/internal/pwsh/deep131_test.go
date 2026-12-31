package pwsh

import (
	"slices"
	"testing"
)

func TestDeep131Argv(t *testing.T) {
	const script = "Write-Output 'a b'\r\n$price=7"
	path, argv := Command("shell-lesson", script)
	if path != "shell-lesson" || !slices.Equal(argv, []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", Preamble + script}) {
		t.Fatal("a script must occupy one argument with UTF-8 configured first")
	}
}
