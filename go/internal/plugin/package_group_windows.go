//go:build windows

package plugin

import (
	"errors"
	"golang.org/x/sys/windows"
	"os/exec"
)

func packageGroup(*exec.Cmd) bool { return false }
func packageRunAlive(pid int, group bool) bool {
	h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if e != nil {
		return !errors.Is(e, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	var code uint32
	return windows.GetExitCodeProcess(h, &code) != nil || code == 259
}
