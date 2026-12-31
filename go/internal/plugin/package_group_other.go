//go:build !unix && !windows

package plugin

import "os/exec"

func packageGroup(*exec.Cmd) bool { return false }

// An unsupported host must not guess that an old mutation has exited.
func packageRunAlive(int, bool) bool { return true }
