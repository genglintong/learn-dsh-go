package learn

import (
	"errors"
	"slices"
	"testing"
)

func Test442ReleaseDesk(t *testing.T) {
	var order []string
	failed := errors.New("flush")
	active := &DeskActivity{Cancel: func() { order = append(order, "cancel") }, Wait: func() { order = append(order, "wait") }}
	release := func() error { order = append(order, "release"); return failed }
	if err := ReleaseDesk(active, release); !errors.Is(err, failed) || !slices.Equal(order, []string{"cancel", "wait", "release"}) {
		t.Fatalf("活动关闭 %v %v", order, err)
	}
	order = nil
	if err := ReleaseDesk(nil, release); !errors.Is(err, failed) || !slices.Equal(order, []string{"release"}) {
		t.Fatalf("空闲关闭 %v %v", order, err)
	}
}
