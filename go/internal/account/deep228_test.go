package account

import (
	"testing"
)

func TestDeep228Wake(t *testing.T) {
	ui := &watcher{notify: make(chan struct{}, 1)}
	host := &watcher{identity: true, notify: make(chan struct{}, 1)}
	count := &watcher{expiries: true, notify: make(chan struct{}, 1)}
	s := &Service{watchers: map[*watcher]struct{}{ui: {}, host: {}, count: {}}}
	s.changed("identity")
	if ui.pending != "" || host.pending != "snapshot" {
		t.Fatal("身份变化只唤醒宿主")
	}
	s.changed("snapshot")
	s.changed("credentials-changed")
	s.changed("snapshot")
	s.changed("session-expired")
	s.changed("session-expired")
	if ui.pending != "credentials-changed" || len(ui.notify) != 1 || count.count != 2 || host.count != 0 {
		t.Fatal("刷新能合并，过期要逐次送达")
	}
}
