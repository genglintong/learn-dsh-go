package filelock

import (
	"context"
	"errors"
	"os"
	"time"
)

var ErrBusy = errors.New("file already locked")

// Acquire takes a nonblocking advisory lock. Closing the returned file releases it.
func Acquire(path string, exclusive bool) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	locked, err := try(file, exclusive)
	if err == nil && locked {
		handle, handleErr := file.Stat()
		current, pathErr := os.Lstat(path)
		if handleErr == nil && pathErr == nil && current.Mode().IsRegular() && os.SameFile(handle, current) {
			return file, nil
		}
		err = errors.New("lock file changed")
	}
	file.Close()
	if err == nil {
		err = ErrBusy
	}
	return nil, err
}

// Wait retries an exclusive advisory lock until it is available or ctx ends.
func Wait(ctx context.Context, path string) (*os.File, error) {
	for ctx.Err() == nil {
		file, err := Acquire(path, true)
		if !errors.Is(err, ErrBusy) {
			return file, err
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
		timer.Stop()
	}
	return nil, ctx.Err()
}
