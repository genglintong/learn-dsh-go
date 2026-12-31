package learn

import (
	"testing"
)

func Test181Owners(t *testing.T) {
	if !WatchVisible("A", "A", false) || !WatchVisible("A", "", false) || !WatchVisible("A", "B", true) {
		t.Fatal("可见的作业消失了")
	}
	if WatchVisible("B", "A", false) || WatchVisible("", "A", false) {
		t.Fatal("普通监听越权")
	}
}
