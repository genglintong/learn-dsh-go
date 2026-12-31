package pwsh

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestCandidateOrder(t *testing.T) {
	apps, sys, custom, last := filepath.Join(t.TempDir(), "apps"), filepath.Join(t.TempDir(), "windows"), filepath.Join(t.TempDir(), "custom tools"), filepath.Join(t.TempDir(), "bin")
	paths := candidates(apps, sys, "\""+custom+"\";; . ;"+last)
	want := []string{filepath.Join(apps, "PowerShell", "7", "pwsh.exe"), filepath.Join(custom, "pwsh.exe"), filepath.Join(last, "pwsh.exe"), filepath.Join(sys, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")}
	if !slices.Equal(paths, want) {
		t.Fatal("candidate executables are out of order or included a current-directory entry")
	}
}
