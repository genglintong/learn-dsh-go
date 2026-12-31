package launcher

import (
	"slices"
	"testing"
)

func TestDeep393Normalize(t *testing.T) {
	base, web, headless := prefix+"base", prefix+"web-app", prefix+"headless"
	previous := []string{base, web, headless}
	cases := []struct {
		name       string
		have, want []string
	}{
		{"headless", previous, []string{base, headless}},
		{"shop", previous, previous},
		{"headless", []string{web, base, headless}, []string{web, base, headless}},
		{"headless", append(slices.Clone(previous), "quote"), []string{base, web, headless, "quote"}},
		{"shop", []string{"quote", prefix + "experimental-schedule-bundle", "tax", prefix + "personalized-recommendations"}, []string{"quote", "tax"}},
	}
	for _, tc := range cases {
		snapshot := slices.Clone(tc.have)
		got := normalize(tc.name, tc.have)
		if !slices.Equal(got, tc.want) || !slices.Equal(snapshot, tc.have) {
			t.Error("只能迁移确定的旧模板，保留定制次序和调用方的切片")
		}
		if !slices.Equal(normalize(tc.name, got), got) {
			t.Error("第二次读取不应产生新的迁移")
		}
	}
}
