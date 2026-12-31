package main

import (
	"os"
	"strings"

	"dsh-lesson/internal/civiltime"
)

func sdkCanonicalTimeZone(name string) string { return civiltime.Canonical(name) }

func sdkProcessTimeZone() string {
	zone, configured := os.LookupEnv("TZ")
	if !configured {
		zone = sdkHostTimeZone()
	}
	zone = strings.TrimPrefix(zone, ":")
	zone = strings.TrimPrefix(zone, "posix/")
	zone = strings.TrimPrefix(zone, "right/")
	if configured && zone == "GMT" {
		return "" // Intl samples a numeric offset for this TZ spelling.
	}
	return civiltime.System(zone)
}
