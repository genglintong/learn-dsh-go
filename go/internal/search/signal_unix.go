//go:build unix

package search

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func killedBy(state *os.ProcessState) string {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		if name := unix.SignalName(status.Signal()); name != "" {
			return name
		}
		return "(unknown)"
	}
	return ""
}
