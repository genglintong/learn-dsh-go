//go:build !unix

package spill

import "os"

// POSIX owner and mode checks are not available on this host.
func owned(os.FileInfo) bool { return false }
