package learn

import (
	"slices"
	"testing"
)

func Test424FileOffer(t *testing.T) {
	for _, tc := range []struct {
		off  bool
		cfg  map[string]bool
		want []string
	}{
		{false, nil, []string{"read_image"}},
		{false, map[string]bool{}, []string{"read", "read_image", "write"}},
		{true, nil, nil},
		{true, map[string]bool{"read": true}, nil},
		{false, map[string]bool{"write": false, "readImage": false}, []string{"read"}},
	} {
		if got := FileOffer(tc.off, tc.cfg); !slices.Equal(got, tc.want) {
			t.Fatalf("应声明 %v，得到 %v。先检查是否禁用，再区分未设置与空配置", tc.want, got)
		}
	}
}
