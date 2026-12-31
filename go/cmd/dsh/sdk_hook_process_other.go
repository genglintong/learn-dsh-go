//go:build !unix

package main

import "os/exec"

func configureHookProcess(_ *exec.Cmd) {}
