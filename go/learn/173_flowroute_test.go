package learn

import (
	"testing"
)

func Test173Route(t *testing.T) {
	model := "unit"
	if MemberModel("root", &model) != "unit" || MemberModel("root", nil) != "root" {
		t.Fatal("兄弟之间不应传递覆盖")
	}
	model = ""
	if MemberModel("root", &model) != "" {
		t.Fatal("显式空串应留给路由层判错")
	}
}
