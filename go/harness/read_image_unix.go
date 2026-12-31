//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package harness

import (
	"os"
	"syscall"
)

func openImageSource(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}
