package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func readBashProcess(pid int) (bashOwnedProcess, error) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return bashOwnedProcess{}, err
	}
	// The command name can contain spaces or parentheses. The remaining
	// fields start after its final closing parenthesis.
	line := string(data)
	end := strings.LastIndexByte(line, ')')
	if end < 0 {
		return bashOwnedProcess{}, fmt.Errorf("missing process stat command")
	}
	fields := strings.Fields(line[end+1:])
	if len(fields) < 20 {
		return bashOwnedProcess{}, fmt.Errorf("incomplete process stat")
	}
	parent, parentErr := strconv.Atoi(fields[1])
	session, sessionErr := strconv.Atoi(fields[3])
	if err := errors.Join(parentErr, sessionErr); err != nil {
		return bashOwnedProcess{}, err
	}
	return bashOwnedProcess{pid: pid, parent: parent, session: session, started: fields[19],
		stopped: fields[0] == "Z" || fields[0] == "X" || fields[0] == "x"}, nil
}

func snapshotBashProcesses() (map[int]bashOwnedProcess, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	rows := make(map[int]bashOwnedProcess)
	for _, entry := range entries {
		if pid, err := strconv.Atoi(entry.Name()); err == nil && pid > 0 {
			if row, err := readBashProcess(pid); err == nil {
				rows[pid] = row
			}
		}
	}
	return rows, nil
}

func signalBashProcess(target bashOwnedProcess, signal syscall.Signal) {
	if target.pid <= 1 {
		return
	}
	fd, err := unix.PidfdOpen(target.pid, 0)
	if err == nil {
		defer unix.Close(fd)
	}
	row, inspectErr := readBashProcess(target.pid)
	if inspectErr != nil || !target.matches(row) || row.stopped {
		return
	}
	if err == nil {
		_ = unix.PidfdSendSignal(fd, signal, nil, 0)
	} else if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EPERM) || errors.Is(err, unix.EINVAL) {
		_ = unix.Kill(row.pid, signal)
	}
}
