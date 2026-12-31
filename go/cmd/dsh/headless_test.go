package main

import (
	"dsh-lesson/internal/launcher"
	"dsh-lesson/profiles"
	"testing"
)

func TestHeadlessLayers(t *testing.T) {
	for _, platform := range []string{"darwin", "windows"} {
		cfg, e := loadSDKLayers(launcher.Start{}, profiles.Headless(platform))
		if e != nil {
			t.Fatal(platform, e)
		}
		if !cfg.commands.Independent || !cfg.commands.DisabledPersistent || cfg.commands.Power != (platform == "windows") || cfg.permissions.defaultPreset != "workspace-write" || cfg.sessions.compression != "zstd" {
			t.Fatal("unexpected base selection")
		}
	}
}
