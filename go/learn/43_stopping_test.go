package learn

import (
	"dsh-lesson/harness"
	"errors"
	"testing"
)

func Test43PendingAtStop(t *testing.T) {
	for _, mode := range []string{"none", "already", "arrived", "block", "fallback", "cap", "broken"} {
		t.Run(mode, func(t *testing.T) {
			queued := ""
			if mode == "already" {
				queued = "old"
			}
			disk := errors.New("disk")
			more, err := ContinueAfterStop(mode == "cap", func() bool { return queued != "" }, func() (bool, string) {
				if mode == "already" {
					t.Fatal("已有输入不应请求停止")
				}
				if mode == "arrived" {
					queued = "later"
				}
				if mode == "fallback" {
					return true, ""
				}
				return mode == "block" || mode == "cap" || mode == "broken", "please check"
			}, func(s string) error {
				if mode == "broken" {
					return disk
				}
				queued = s
				return nil
			})
			want := map[string]string{"already": "old", "arrived": "later", "block": "please check", "fallback": "continue: blocked by Stop hook"}[mode]
			var failure error
			if mode == "cap" {
				failure = harness.Code("round_limit")
			} else if mode == "broken" {
				failure = disk
			}
			if more != (want != "") || queued != want || !errors.Is(err, failure) {
				t.Fatalf("继续=%v，输入=%q，错误=%v", more, queued, err)
			}
		})
	}
}
