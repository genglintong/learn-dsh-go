// Package atomicwrite coordinates local writers of DSH-compatible files.
package atomicwrite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func createPIDFile(path, record string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.WriteString(file, record)
	if err = errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(path)
	}
	return err
}

func readPIDFile(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 64 {
		return ""
	}
	return string(data)
}

func holderExited(record string) bool {
	text, hasNewline := strings.CutSuffix(record, "\n")
	if !hasNewline || text == "" || strings.IndexFunc(text, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return false
	}
	pid, err := strconv.ParseUint(text, 10, 31)
	if err != nil || pid == 0 || pid == uint64(os.Getpid()) {
		return false
	}
	process, err := os.FindProcess(int(pid))
	if err != nil {
		return errors.Is(err, syscall.ESRCH) || runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(87))
	}
	defer process.Release()
	err = process.Signal(syscall.Signal(0))
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH)
}

func takeOver(path, owner string) bool {
	record := readPIDFile(path)
	if !holderExited(record) {
		return false
	}
	hash := sha256.Sum256([]byte(record))
	claim := path + ".takeover-" + hex.EncodeToString(hash[:8])
	if createPIDFile(claim, owner) != nil {
		return false
	}
	defer os.Remove(claim)
	return readPIDFile(path) == record && holderExited(record) && os.Remove(path) == nil
}

// Use the original PID lock and takeover claim so the official process and both
// course ports serialize read-modify-write while ordinary reads stay lock-free.
func Acquire(ctx context.Context, target string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return nil, err
	}
	wait, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	path := target + ".lock"
	owner := strconv.Itoa(os.Getpid()) + "\n"
	for delay := 20 * time.Millisecond; wait.Err() == nil; delay = min(delay*2, 200*time.Millisecond) {
		err := createPIDFile(path, owner)
		if err == nil {
			// One release must not delete a later lock held by this process.
			return sync.OnceFunc(func() {
				if readPIDFile(path) == owner {
					_ = os.Remove(path)
				}
			}), nil
		}
		if !errors.Is(err, os.ErrExist) {
			if !errors.Is(err, os.ErrPermission) {
				return nil, err
			}
			if _, statErr := os.Lstat(path); statErr != nil {
				return nil, err
			}
		}
		if takeOver(path, owner) {
			continue
		}
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-wait.Done():
			timer.Stop()
			return nil, wait.Err()
		}
	}
	return nil, wait.Err()
}
