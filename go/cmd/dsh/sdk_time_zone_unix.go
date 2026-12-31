//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
)

func sdkHostTimeZone() string {
	if path, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if _, zone, ok := strings.Cut(path, "/zoneinfo/"); ok {
			return zone
		}
	}
	// Some Unix distributions copy the zone file and keep its name separately.
	if name, err := os.ReadFile("/etc/timezone"); err == nil {
		return strings.TrimSpace(string(name))
	}
	return ""
}
