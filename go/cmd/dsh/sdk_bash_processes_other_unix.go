//go:build unix && !darwin && !linux

package main

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func snapshotBashProcesses() (map[int]bashOwnedProcess, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "/bin/ps", "-axo", "pid=,ppid=,stat=,lstart=")
	command.Env = []string{"LC_ALL=C"}
	data, err := command.Output()
	if err != nil {
		return nil, err
	}
	rows := make(map[int]bashOwnedProcess)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		parent, parentErr := strconv.Atoi(fields[1])
		if pidErr == nil && parentErr == nil {
			rows[pid] = bashOwnedProcess{pid: pid, parent: parent, started: strings.Join(fields[3:], " "),
				stopped: strings.HasPrefix(fields[2], "Z")}
		}
	}
	return rows, nil
}

func readBashProcess(pid int) (bashOwnedProcess, error) {
	rows, err := snapshotBashProcesses()
	return rows[pid], err
}

func signalBashProcess(target bashOwnedProcess, signal syscall.Signal) {
	row, err := readBashProcess(target.pid)
	if err == nil && target.matches(row) && !row.stopped && row.pid > 1 {
		_ = syscall.Kill(row.pid, signal)
	}
}
