package filelock

import (
	"context"
	"errors"
	"os"
	"time"
)

var (
	ErrBusy     = errors.New("file already locked")
	errReplaced = errors.New("lock file changed")
)

// Acquire takes a nonblocking advisory lock. Closing the returned file releases it.
func Acquire(path string, exclusive bool) (*os.File, error) {
	return acquire(path, exclusive, os.Lstat)
}

func acquire(path string, exclusive bool, inspect func(string) (os.FileInfo, error)) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|lockOpenFlags, 0600)
	if err != nil {
		return nil, err
	}
	if err := verifyLock(file, path, exclusive, inspect); err != nil {
		if closeErr := file.Close(); closeErr != nil {
			return nil, closeErr
		}
		return nil, err
	}
	return file, nil
}

// The descriptor can be locked successfully even though the path has been
// replaced. Only disappearance and a different regular file are retryable.
func verifyLock(file *os.File, path string, exclusive bool, inspect func(string) (os.FileInfo, error)) error {
	locked, err := try(file, exclusive)
	if err != nil {
		return err
	}
	if !locked {
		return ErrBusy
	}
	held, err := file.Stat()
	if err != nil {
		return err
	}
	current, err := inspect(path)
	if errors.Is(err, os.ErrNotExist) {
		return errReplaced
	}
	if err != nil {
		return err
	}
	if !held.Mode().IsRegular() || !current.Mode().IsRegular() {
		return errors.New("invalid lock file")
	}
	if !os.SameFile(held, current) {
		return errReplaced
	}
	return nil
}

// AcquireSession uses the bounded reopen rule of the JSONL session writer.
// It never waits for an existing owner. Wait's cancellable policy is separate.
func AcquireSession(path string) (*os.File, error) {
	return acquireSession(path, os.Lstat)
}

func acquireSession(path string, inspect func(string) (os.FileInfo, error)) (*os.File, error) {
	for attempt := 0; attempt < 3; attempt++ {
		file, err := acquire(path, true, inspect)
		if !errors.Is(err, errReplaced) {
			return file, err
		}
	}
	return nil, ErrBusy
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
