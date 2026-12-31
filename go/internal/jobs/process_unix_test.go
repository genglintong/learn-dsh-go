//go:build unix

package jobs

import (
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

// Model the group, not a real PID. Once 0 reports absence a subsequent
// successful probe could refer to a completely unrelated process.
func TestGroupGrace(t *testing.T) {
	for _, mode := range []string{"gone", "graceful", "stubborn", "unobservable", "zombie"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				deadline := start.Add(100 * time.Millisecond)
				lost, killed := false, false
				finishGroup(deadline, func(sig syscall.Signal) error {
					if lost {
						t.Fatal("used a stale process group")
					}
					switch sig {
					case 0:
						if mode == "unobservable" {
							lost = true
							return syscall.EPERM
						}
						if mode == "gone" || mode == "graceful" && time.Since(start) >= 40*time.Millisecond || killed && mode != "zombie" {
							lost = true
							return syscall.ESRCH
						}
					case syscall.SIGKILL:
						if killed || !time.Now().Equal(deadline) {
							t.Fatal("deadline shortened, extended or applied twice")
						}
						killed = true
					default:
						t.Fatal("unexpected signal")
					}
					return nil
				})
				if killed != (mode == "stubborn" || mode == "zombie") {
					t.Fatal("wrong escalation")
				}
				if mode == "zombie" && time.Since(start) > 1120*time.Millisecond {
					t.Fatal("unbounded post-kill drain")
				}
			})
		})
	}
}
