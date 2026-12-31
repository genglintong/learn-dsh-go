//go:build !darwin && !dragonfly && !freebsd && !illumos && !linux && !netbsd && !openbsd && !windows

package filelock

import (
	"errors"
	"os"
)

func try(_ *os.File, _ bool) (bool, error) {
	return false, errors.New("file locking unsupported")
}
