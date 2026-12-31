//go:build unix

package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"dsh-lesson/harness"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

type sdkBashHost struct {
	file         *os.File
	process      *os.Process
	processTree  bashProcessTree
	trackingDone chan struct{}
}

func (terminal *sdkBashTerminal) start(command *exec.Cmd) error {
	config := terminal.config
	file, err := pty.StartWithSize(command, &pty.Winsize{Rows: uint16(config.rows), Cols: uint16(config.cols)})
	if err != nil {
		return err
	}
	terminal.file = pollablePTY(file)
	terminal.process = command.Process
	terminal.processTree = newBashProcessTree(command.Process.Pid)
	terminal.trackingDone = make(chan struct{})
	go terminal.watchProcesses()
	return nil
}

func (terminal *sdkBashTerminal) wait(command *exec.Cmd) {
	_ = command.Wait()
	terminal.status = "[shell exited]"
	if state := command.ProcessState; state != nil {
		if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			terminal.status = fmt.Sprintf("[shell killed by signal: %s]", signalName(status.Signal()))
		} else {
			terminal.status = fmt.Sprintf("[shell exited: code %d]", state.ExitCode())
		}
	}
	close(terminal.exited)
}

func (terminal *sdkBashTerminal) inspectForeground(handle func(int)) {
	conn, err := terminal.file.SyscallConn()
	if err != nil {
		return
	}
	_ = conn.Control(func(fd uintptr) {
		value, err := unix.IoctlGetInt(int(fd), unix.TIOCGPGRP)
		// TIOCGPGRP fills a pid_t, which occupies the first four bytes of value.
		group := *(*int32)(unsafe.Pointer(&value))
		if err == nil && group > 1 {
			handle(int(group))
		}
	})
}

func (terminal *sdkBashTerminal) interruptForeground() bool {
	delivered := false
	terminal.inspectForeground(func(group int) { delivered = unix.Kill(-group, unix.SIGINT) == nil })
	return delivered
}

func (terminal *sdkBashTerminal) watchProcesses() {
	defer close(terminal.trackingDone)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-terminal.stopTracking:
			return
		case <-terminal.exited:
			return
		case <-ticker.C:
			terminal.mu.Lock()
			active := terminal.transcript.prompt != nil
			terminal.mu.Unlock()
			if active {
				_ = terminal.processTree.observe()
			}
		}
	}
}

// Some Unix PTY masters arrive as blocking os.Files. Reopen the descriptor
// with Go's poller so closing the terminal also interrupts protocol writes.
func pollablePTY(master *os.File) *os.File {
	if master.SetDeadline(time.Time{}) == nil {
		return master
	}
	conn, err := master.SyscallConn()
	if err != nil {
		return master
	}
	var fd int
	var dupErr error
	err = conn.Control(func(raw uintptr) {
		syscall.ForkLock.RLock()
		defer syscall.ForkLock.RUnlock()
		fd, dupErr = syscall.Dup(int(raw))
		if dupErr == nil {
			syscall.CloseOnExec(fd)
		}
	})
	if err != nil || dupErr != nil {
		return master
	}
	if syscall.SetNonblock(fd, true) != nil {
		_ = syscall.Close(fd)
		return master
	}
	file := os.NewFile(uintptr(fd), master.Name())
	if file.SetDeadline(time.Time{}) != nil {
		_ = syscall.SetNonblock(fd, false)
		_ = file.Close()
		return master
	}
	_ = master.Close()
	return file
}

func signalName(signal syscall.Signal) string {
	switch signal {
	case syscall.SIGKILL:
		return "SIGKILL"
	case syscall.SIGTERM:
		return "SIGTERM"
	case syscall.SIGHUP:
		return "SIGHUP"
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGQUIT:
		return "SIGQUIT"
	default:
		return signal.String()
	}
}

func (terminal *sdkBashTerminal) closeHost() error {
	<-terminal.trackingDone
	// Once Wait has reaped the owner, observe cannot establish ownership
	// of new processes. Still drain any children tracked before exit.
	select {
	case <-terminal.exited:
		if len(terminal.processTree.children) == 0 {
			return nil
		}
	default:
	}
	stoppedDescendants := terminal.processTree.stopDescendants(terminal.disposeGrace)
	_ = terminal.process.Signal(syscall.SIGTERM)
	timer := time.NewTimer(terminal.disposeGrace)
	select {
	case <-terminal.exited:
		timer.Stop()
	case <-timer.C:
		_ = terminal.process.Kill()
		_ = terminal.file.Close()
		timer.Reset(terminal.disposeGrace)
		defer timer.Stop()
		select {
		case <-terminal.exited:
		case <-timer.C:
			return harness.Code("terminal_cleanup_failed")
		}
	}
	if (len(terminal.processTree.children) > 0 && !terminal.processTree.stopDescendants(terminal.disposeGrace)) || !stoppedDescendants {
		return harness.Code("terminal_cleanup_failed")
	}
	return nil
}
