package launcher

import "testing"

func TestDeep391Mode(t *testing.T) {
	for _, tc := range []struct {
		modes         []Mode
		args, patches []string
		want          Mode
		reject        bool
	}{
		{nil, []string{"--help"}, nil, Run, false},
		{[]Mode{Schema}, nil, []string{"price.yml"}, Schema, false},
		{[]Mode{Defaults}, nil, nil, Defaults, false},
		{[]Mode{Dump}, nil, []string{"one", "two"}, Dump, false},
		{[]Mode{Dump, Defaults}, nil, nil, Run, true},
		{[]Mode{Schema}, []string{"--help"}, nil, Run, true},
		{[]Mode{Defaults}, nil, []string{"price.yml"}, Run, true},
	} {
		r := Request{Name: "shop", Args: tc.args, Patches: tc.patches}
		err := r.validateDump(tc.modes)
		if (err != nil) != tc.reject || r.Mode != tc.want {
			t.Errorf("模式 %v 应拒绝=%t，失败时不能提交模式", tc.modes, tc.reject)
		}
	}
	r, err := Parse([]string{"shop", string(Dump), string(Dump)})
	if err != nil || r.Mode != Dump {
		t.Error("同一个布尔开关写两次仍是同一种模式")
	}
}
