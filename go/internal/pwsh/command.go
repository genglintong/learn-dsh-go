// Package pwsh builds the independent process arguments and the one-line
// protocol used by the persistent terminal. Neither mode loads user profiles.
package pwsh

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

func Resolve(path string) string {
	if path != "" {
		return path
	}
	if runtime.GOOS == "windows" {
		programFiles, systemRoot := os.Getenv("ProgramFiles"), os.Getenv("SystemRoot")
		if programFiles == "" {
			programFiles = "C:\\Program Files"
		}
		if systemRoot == "" {
			systemRoot = "C:\\Windows"
		}
		for _, name := range candidates(programFiles, systemRoot, os.Getenv("PATH")) {
			if info, err := os.Lstat(name); err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
				return name
			}
		}
	}
	return "pwsh"
}

// PATH entries may be quoted on Windows. Never search a workspace-relative
// directory for an interpreter. Keep aliases without resolving their targets.
func candidates(programFiles, systemRoot, path string) []string {
	out := []string{filepath.Join(programFiles, "PowerShell", "7", "pwsh.exe")}
	for _, dir := range strings.Split(path, ";") {
		dir = strings.Trim(strings.TrimSpace(dir), "\"")
		if filepath.IsAbs(dir) {
			out = append(out, filepath.Join(dir, "pwsh.exe"))
		}
	}
	return append(out, filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe"))
}

func Command(path, command string) (string, []string) {
	return Resolve(path), []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", Preamble + command}
}

// Avoid recording subsequent model commands in the user's interactive history.
const PrivateHistory = "if (Get-Module PSReadLine) { Set-PSReadLineOption -HistorySaveStyle SaveNothing }; "

func Environment(env []string) []string {
	out := make([]string, 0, len(env)+5)
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(name) {
		case "PS1", "PROMPT_COMMAND", "PSMODULEPATH", "BASH_ENV", "NO_COLOR", "PAGER", "GIT_PAGER", "POWERSHELL_TELEMETRY_OPTOUT", "POWERSHELL_UPDATECHECK":
			continue
		}
		out = append(out, entry)
	}
	return append(out, "NO_COLOR=1", "PAGER=cat", "GIT_PAGER=cat", "POWERSHELL_TELEMETRY_OPTOUT=1", "POWERSHELL_UPDATECHECK=Off")
}

// One physical input line. New escapes must not be escaped a second time.
var escapes = strings.NewReplacer("`", "``", "\"", "`\"", "$", "`$", "\r", "", "\n", "`n", "\x1b", "`e")

func Quote(command string) string { return escapes.Replace(command) }

func Markers(nonce string) (string, string) {
	return "__DSH_PERSISTENT_PWSH_START_" + nonce + "__", "__DSH_PERSISTENT_PWSH_END_" + nonce + ":"
}

func Wrap(command, start, end string) string {
	return "Write-Output '" + start + "'; $LASTEXITCODE = $null; $__s = 1; try { Invoke-Expression \"" + Quote(command) + "\"; $__ok = $? } catch { $__ok = $false }; if ($null -ne $LASTEXITCODE) { $__s = [int]$LASTEXITCODE } else { $__s = if ($__ok) { 0 } else { 1 } }; Write-Output ('" + end + "' + $__s)"
}

// Footer distinguishes a typed line containing the marker from an actual
// status line. Some PTYs pad the number with spaces before the newline.
func Footer(text, end string) (int, bool) {
	at := strings.LastIndex(text, end)
	if at < 0 {
		return 0, false
	}
	line, _, ok := strings.Cut(text[at+len(end):], "\n")
	if !ok {
		return 0, false
	}
	raw := strings.TrimRight(strings.TrimSuffix(line, "\r"), " ")
	n, err := strconv.ParseUint(raw, 10, 32)
	return int(n), err == nil
}

func Status(code int) string {
	if code == 0 {
		return ""
	}
	return "[exit code: " + strconv.Itoa(code) + "]"
}
