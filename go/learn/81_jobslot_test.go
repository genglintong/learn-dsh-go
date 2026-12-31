package learn

import "testing"

func Test81Seats(t *testing.T) {
	seats := []JobSeat{{"a", "stopping"}, {"b", "running"}, {"a", "completed"}}
	for _, v := range []struct {
		limit            int
		bg, ctl, promote bool
		want             string
	}{
		{1, true, true, true, "full"}, {1, false, true, true, "direct"},
		{2, true, true, false, "background"}, {2, false, true, true, "track"},
		{2, false, false, true, "direct"}, {2, true, false, true, "no-controller"},
	} {
		got := ChooseJob(seats, "a", v.limit, v.bg, v.ctl, v.promote)
		if got != v.want {
			t.Errorf("上限 %d，后台 %t，控制器 %t，接管 %t，期望 %s，得到 %s", v.limit, v.bg, v.ctl, v.promote, v.want, got)
		}
	}
}
