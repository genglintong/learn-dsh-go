package learn

import "testing"

func Test446ChooseDeskZone(t *testing.T) {
	local := []string{"Asia/Shanghai"}
	for _, c := range []struct {
		now, interval int
		other         []string
		want          string
		send, ask     bool
	}{
		{699, 600, nil, "", false, false}, {700, 600, local, "Asia/Shanghai", true, false},
		{701, 600, []string{"UTC"}, "UTC", true, true}, {50, 600, nil, "Asia/Shanghai", true, false},
		{100, 0, nil, "Asia/Shanghai", true, false},
	} {
		z, send, ask := ChooseDeskZone(c.now, 100, c.interval, local, c.other)
		if z != c.want || send != c.send || ask != c.ask {
			t.Fatalf("%d 时 %q 发送 %t 询问 %t", c.now, z, send, ask)
		}
	}
	if z, send, ask := ChooseDeskZone(10, 0, 600, nil, nil); z != "UTC" || !send || !ask {
		t.Fatal("无报告也需澄清")
	}
}
