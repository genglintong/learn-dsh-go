package learn

import "testing"

func Test65MeasureText(t *testing.T) {
	for _, tc := range []struct {
		text string
		want TextMeasure
	}{
		{"", TextMeasure{0, 0, 4}}, {"ABCD", TextMeasure{4, 4, 5}}, {"X中😀", TextMeasure{8, 4, 5}},
		{"X中😀!", TextMeasure{9, 5, 6}}, {"😀😀😀", TextMeasure{12, 6, 6}},
	} {
		m := MeasureText(tc.text)
		t.Logf("%q → %+v", tc.text, m)
		if m != tc.want {
			t.Errorf("want %+v", tc.want)
		}
	}
	if MeasureText("A").Tokens+MeasureText("B").Tokens != 10 {
		t.Error("块开销必须分别计算")
	}
}
