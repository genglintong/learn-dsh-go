//go:build unix

package plugin

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func packageGroup(cmd *exec.Cmd) bool {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil || cmd.Process.Pid <= 1 {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	return true
}
func packageRunAlive(pid int, group bool) bool {
	if group && pid > 1 {
		pid = -pid
	}
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
