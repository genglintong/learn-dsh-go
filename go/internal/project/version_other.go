//go:build !darwin && !linux

package project

import "os"

// Other platforms retain identity, size, mtime and mode checks.
func sameChangeTime(a, b os.FileInfo) bool { return true }
