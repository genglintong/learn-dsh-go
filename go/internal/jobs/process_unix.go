//go:build unix

package jobs

import (
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// A command, its shell and its ordinary children form one owned process
// group. Never signal the SDK's process group.
func isolate(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// A shell can exit immediately on TERM while a child is still cleaning up
// with both pipes closed. Start the deadline here. Neither Wait nor the
// job's own timers may shorten or extend it.
func (r *Registry) terminate(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil || cmd.Process.Pid <= 1 {
		return
	}
	pgid := cmd.Process.Pid
	deadline := time.Now().Add(time.Duration(r.cfg.Grace) * time.Millisecond)
	send := func(sig syscall.Signal) error { return syscall.Kill(-pgid, sig) }
	if send(syscall.SIGTERM) != nil {
		return
	}
	r.groups.Go(func() { finishGroup(deadline, send) })
}

// Signal 0 observes the group without disturbing it. Once the group is
// absent we must never send to its potentially reusable number again.
func finishGroup(deadline time.Time, send func(syscall.Signal) error) {
	for send(0) == nil {
		if remaining := time.Until(deadline); remaining > 0 {
			time.Sleep(min(15*time.Millisecond, remaining))
			continue
		}
		if send(syscall.SIGKILL) == nil {
			// A successful signal only schedules exit. Bound the post-kill
			// drain in case an external parent retains a zombie.
			until := time.Now().Add(time.Second)
			for send(0) == nil && time.Now().Before(until) {
				time.Sleep(15 * time.Millisecond)
			}
		}
		return
	}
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
