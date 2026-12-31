package learn

import (
	"testing"
)

func Test359Parent(t *testing.T) {
	dirs := map[string]string{"/": "/", "/alias": "/shop", "/shop": "/shop", "/file": ""}
	for _, in := range []string{"/alias/new/patch", "/shop/new/patch", "/alias/./old/../new/patch"} {
		if name, ok := WatchTarget(in, dirs); !ok || name != "/shop/new/patch" {
			t.Error(in, name)
		}
	}
	for _, in := range []string{"relative", "/file/patch"} {
		if _, ok := WatchTarget(in, dirs); ok {
			t.Error(in)
		}
	}
	if _, ok := WatchTarget("/lost/patch", nil); ok {
		t.Error("没有可用根")
	}
}
