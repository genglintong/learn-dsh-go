package learn

import (
	"testing"
)

func Test376Grants(t *testing.T) {
	dirs := []string{"/X", "/Y", "/X"}
	if got := PolicyPreview("workspace-write", "never", dirs); got != "workspace-write /X /Y / never" {
		t.Error(got)
	}
	if got := PolicyPreview("read-only", "ask", dirs); got != "read-only / ask" {
		t.Error(got)
	}
	if got := PolicyPreview("danger-full-access", "never", dirs); got != "danger-full-access / never" {
		t.Error(got)
	}
}
