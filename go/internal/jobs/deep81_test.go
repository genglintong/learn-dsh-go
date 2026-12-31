package jobs

import "testing"

func TestDeep81Admission(t *testing.T) {
	c := Default()
	c.Controls = true
	c.Limit = 1
	r := New(c)
	r.jobs["busy"] = &job{owner: Owner{ID: "desk"}, tracked: true, status: "stopping"}
	r.jobs["done"] = &job{owner: Owner{ID: "other"}, tracked: true, status: "completed"}
	r.jobs["plain"] = &job{owner: Owner{ID: "other"}, status: "running"}
	for _, v := range []struct {
		id          string
		bg, tracked bool
		code        string
	}{
		{"desk", true, false, "JOB_LIMIT_REACHED"}, {"desk", false, false, ""},
		{"other", true, true, ""}, {"other", false, true, ""},
	} {
		got, fail := r.admit(Command{Owner: Owner{ID: v.id}, Background: v.bg})
		code := ""
		if fail != nil {
			code = string(fail.Code)
		}
		if got != v.tracked || code != v.code {
			t.Errorf("%s 后台 %t，预期登记 %t 和 %q，得到 %t 和 %q", v.id, v.bg, v.tracked, v.code, got, code)
		}
	}
	r.cfg.Controls = false
	if _, err := r.admit(Command{Background: true}); err == nil || err.Code != "JOB_CONTROLLER_UNAVAILABLE" {
		t.Error("缺控制器时不能脱离")
	}
	if len(r.jobs) != 3 {
		t.Fatal("准入检查不应预先分配作业")
	}
}
