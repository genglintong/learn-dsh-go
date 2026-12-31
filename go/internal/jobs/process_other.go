//go:build !unix

package jobs

import "os/exec"

func isolate(*exec.Cmd) {}
func (r *Registry) terminate(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
func exitSignal(*exec.Cmd) string { return "" }
