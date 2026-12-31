//go:build !darwin && !dragonfly && !freebsd && !illumos && !linux && !netbsd && !openbsd

package harness

import "os"

func openImageSource(path string) (*os.File, error) { return os.Open(path) }
