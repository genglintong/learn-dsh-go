package learn

import (
	"testing"
)

func Test118Boundary(t *testing.T) {
	for _, pair := range [][2]string{{"lead", "price/math"}, {"price", "price/math"}, {"price", "price/math/more"}} {
		if !MayStop(pair[0], pair[1]) {
			t.Fatal("未识别后代", pair)
		}
	}
	for _, pair := range [][2]string{{"price", "price2/math"}, {"price", "price"}, {"price/math", "price"}, {"price", "tax"}, {"lead", "lead"}, {"lead", ""}} {
		if MayStop(pair[0], pair[1]) {
			t.Fatal("越过路径边界", pair)
		}
	}
}
