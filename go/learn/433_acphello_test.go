package learn

import "testing"

func Test433EditorHello(t *testing.T) {
	for _, c := range []struct {
		version int
		store   bool
		inputs  []string
		want    bool
	}{
		{99, true, []string{"text"}, false}, {1, true, []string{"image", "text"}, true},
		{2, false, []string{"image"}, false}, {99, true, nil, false}, {0, true, []string{"image_url"}, false},
	} {
		if got := EditorHello(c.version, c.store, c.inputs); got != (EditorReply{1, c.want}) {
			t.Fatalf("请求 v%d 存储 %t 输入 %v，收到 %+v", c.version, c.store, c.inputs, got)
		}
	}
}
