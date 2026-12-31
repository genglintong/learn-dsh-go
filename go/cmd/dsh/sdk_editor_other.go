//go:build !darwin && !linux && (unix || windows)

package main

func (terminal *sdkBashTerminal) lineEditing() bool { return true }
