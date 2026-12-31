package progress

import "testing"

func TestDeep72Canonical(t *testing.T) {
	for _, tc := range [][2]string{
		{`{"z":1.0,"a":{"q":-0,"p":"<ok>"}}`, `{"a":{"p":"<ok>","q":0},"z":1}`},
		{`{"nested":[{"b":"1","a":2},3,1]}`, `{"nested":[{"a":2,"b":"1"},3,1]}`},
		{`{"a":1,"10":2,"2":3,"01":4}`, `{"2":3,"10":2,"01":4,"a":1}`},
		{`{"\ue000":1,"😀":2}`, `{"😀":2,"":1}`},
		{`{"text":"\u2028\\u2029"}`, "{\"text\":\"\u2028\\\\u2029\"}"},
		{"", "{}"},
	} {
		got := Canonical(tc[0])
		t.Logf("%s → %q", tc[0], got)
		if got != tc[1] || Canonical(got) != got {
			t.Errorf("want %q", tc[1])
		}
	}
	if Canonical(`{"a":[1,2]}`) == Canonical(`{"a":[2,1]}`) {
		t.Error("数组顺序被丢掉")
	}
	if Preview("A😀Z", 3) != "A😀… (+1 more chars)" {
		t.Error("预览使用 UTF-16 单元")
	}
}
