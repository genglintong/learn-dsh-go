//go:build !unix

package search

import "os"

func killedBy(*os.ProcessState) string { return "" }
