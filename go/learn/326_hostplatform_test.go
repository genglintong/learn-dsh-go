package learn

import (
	"testing"
)

func Test326Platforms(t *testing.T) {
	if !HostSupports("darwin", false, nil) || !HostSupports("linux", true, []string{"wsl"}) {
		t.Fatal("不限制或明确支持子系统")
	}
	if HostSupports("linux", false, []string{"wsl"}) || HostSupports("win32", true, []string{"wsl"}) || HostSupports("linux", false, []string{}) {
		t.Fatal("不把普通系统当作 WSL")
	}
}
