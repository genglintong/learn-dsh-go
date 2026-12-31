package filelock

import (
	"os"
	"syscall"
	"unsafe"
)

var lockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

const lockOpenFlags = 0

func try(file *os.File, exclusive bool) (bool, error) {
	const (
		failImmediately = 1
		exclusiveLock   = 2
		lockViolation   = syscall.Errno(33)
	)
	flags := uintptr(failImmediately)
	if exclusive {
		flags |= exclusiveLock
	}
	var position syscall.Overlapped
	locked, _, err := lockFileEx.Call(file.Fd(), flags, 0, 1, 0, uintptr(unsafe.Pointer(&position)))
	if locked != 0 {
		return true, nil
	}
	if err == lockViolation {
		return false, nil
	}
	return false, err
}
