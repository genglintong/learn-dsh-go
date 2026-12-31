package learn

import (
	"slices"
	"testing"
)

func Test175Guard(t *testing.T) {
	names := []string{"early", "invalid", "recorded", "late"}
	got := AllowedEffects(names)
	if !slices.Equal(got, names[:3]) || !slices.Equal(AllowedEffects(names[:2]), names[:2]) {
		t.Fatal(got)
	}
	got[0] = "bad"
	if names[0] != "early" {
		t.Fatal("修改了调用队列")
	}
}
