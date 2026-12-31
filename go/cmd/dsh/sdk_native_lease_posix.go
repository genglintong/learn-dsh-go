//go:build !windows

package main

import (
	"os"

	"dsh-lesson/internal/filelock"
)

func syncNativeDirectory(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return file.Sync()
}

func publishNativeFile(from, to string) error { return os.Link(from, to) }

func nativeSDKLease(path string) (func(), error) {
	lock, err := filelock.AcquireSession(path)
	if err != nil {
		return nil, err
	}
	return func() { _ = lock.Close() }, nil
}
