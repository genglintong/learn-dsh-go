//go:build linux || darwin

package main

import "golang.org/x/sys/unix"

func (terminal *sdkBashTerminal) lineEditing() bool {
	conn, err := terminal.file.SyscallConn()
	if err != nil {
		return false
	}
	raw := false
	_ = conn.Control(func(fd uintptr) {
		mode, err := unix.IoctlGetTermios(int(fd), editorRequest)
		raw = err == nil && mode.Iflag&unix.ICRNL == 0
	})
	return raw
}
