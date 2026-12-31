//go:build unix

package jobs

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

// A command, its shell and its ordinary children form one owned process
// group. Never signal the SDK's process group.
func isolate(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
func stop(cmd *exec.Cmd, force bool) {
	if cmd.Process == nil || cmd.Process.Pid <= 1 {
		return
	}
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	_ = syscall.Kill(-cmd.Process.Pid, sig)
}
func exitSignal(cmd *exec.Cmd) string {
	if cmd.ProcessState == nil {
		return ""
	}
	status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() {
		return ""
	}
	return unix.SignalName(status.Signal())
}
