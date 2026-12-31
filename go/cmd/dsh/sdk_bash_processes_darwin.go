package main

import (
	"fmt"
	"syscall"

	"golang.org/x/sys/unix"
)

func bashProcessFromKinfo(info *unix.KinfoProc) bashOwnedProcess {
	process := info.Proc
	return bashOwnedProcess{pid: int(process.P_pid), parent: int(info.Eproc.Ppid),
		started: fmt.Sprintf("%d.%d", process.P_starttime.Sec, process.P_starttime.Usec), stopped: process.P_stat == 5} // SZOMB
}

func readBashProcess(pid int) (bashOwnedProcess, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return bashOwnedProcess{}, err
	}
	return bashProcessFromKinfo(info), nil
}

func snapshotBashProcesses() (map[int]bashOwnedProcess, error) {
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	rows := make(map[int]bashOwnedProcess, len(processes))
	for i := range processes {
		row := bashProcessFromKinfo(&processes[i])
		rows[row.pid] = row
	}
	return rows, nil
}

func signalBashProcess(target bashOwnedProcess, signal syscall.Signal) {
	row, err := readBashProcess(target.pid)
	if err == nil && target.matches(row) && !row.stopped && row.pid > 1 {
		_ = unix.Kill(row.pid, signal)
	}
}
