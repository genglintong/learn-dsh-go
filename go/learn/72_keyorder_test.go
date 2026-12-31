package learn

import "testing"

func Test72SameCall(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{`{"file_path":"f","offset":1}`, `{ "offset": 1.0, "file_path":"f"}`, true},
		{`{"a":[{"x":1,"y":"2"}]}`, `{"a":[{"y":"2","x":1}]}`, true},
		{`{"a":[1,2]}`, `{"a":[2,1]}`, false},
		{`{"a":1}`, `{"a":"1"}`, false},
		{`{"a":" A"}`, `{"a":"A"}`, false},
		{`{"a":"prefix-left"}`, `{"a":"prefix-right"}`, false},
		{"{", "{", false}, {"null", "null", false},
	} {
		same := SameCall(tc.a, tc.b)
		t.Logf("%s 与 %s → %t", tc.a, tc.b, same)
		if same != tc.want {
			t.Errorf("want %t", tc.want)
		}
	}
}
