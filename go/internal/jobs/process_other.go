//go:build !unix

package jobs

import "os/exec"

func isolate(*exec.Cmd) {}
func stop(cmd *exec.Cmd, force bool) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
func exitSignal(*exec.Cmd) string { return "" }
