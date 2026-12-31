package pwsh

import (
	"slices"
	"testing"
)

func TestDeep132Environment(t *testing.T) {
	original := []string{"ps1=old", "PROMPT_COMMAND=old", "PSModulePath=modules", "BASH_ENV=old", "nO_cOlor=0", "LANG=C", "PATH=tools", "POWERSHELL_UPDATECHECK=Default"}
	snapshot := slices.Clone(original)
	env := Environment(original)
	want := []string{"LANG=C", "PATH=tools", "NO_COLOR=1", "PAGER=cat", "GIT_PAGER=cat", "POWERSHELL_TELEMETRY_OPTOUT=1", "POWERSHELL_UPDATECHECK=Off"}
	if !slices.Equal(env, want) || !slices.Equal(original, snapshot) {
		t.Fatal("PowerShell environment overrides are incomplete or changed the caller's slice")
	}
}
