package main

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"dsh-lesson/internal/filelock"
	"golang.org/x/sys/windows"
)

var (
	nativeKernel  = windows.NewLazySystemDLL("kernel32.dll")
	nativeCreate  = nativeKernel.NewProc("CreateSemaphoreW")
	nativeRelease = nativeKernel.NewProc("ReleaseSemaphore")
)

func syncNativeDirectory(string) error { return nil }

func publishNativeFile(from, to string) error {
	existing, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(existing, target, windows.MOVEFILE_WRITE_THROUGH)
}

func nativeSDKLease(path string) (func(), error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(strings.ToLower(absolute)))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Local\dsh-session-lock-%x`, digest))
	if err != nil {
		return nil, err
	}
	handle, _, err := nativeCreate.Call(0, 1, 1, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return nil, err
	}
	closeHandle := func() { _ = windows.CloseHandle(windows.Handle(handle)) }
	wait, err := windows.WaitForSingleObject(windows.Handle(handle), 0)
	if err != nil || wait != windows.WAIT_OBJECT_0 {
		closeHandle()
		if wait == uint32(windows.WAIT_TIMEOUT) {
			return nil, filelock.ErrBusy
		}
		if err == nil {
			err = windows.ERROR_INVALID_DATA
		}
		return nil, err
	}
	return func() {
		_, _, _ = nativeRelease.Call(handle, 1, 0)
		closeHandle()
	}, nil
}
