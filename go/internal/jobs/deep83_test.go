package jobs

import "testing"

func TestDeep83Trim(t *testing.T) {
	var d delta
	d.push(false, []byte("0123456789"), 8)
	d.push(false, []byte("ABCDEF"), 8)
	if d.size != 6 || len(d.chunks) != 1 || !d.gap || d.total != 16 || string(d.chunks[0].data) != "ABCDEF" {
		t.Fatal("同通道的两个采样批次不能拼接成一块再裁")
	}
	var other delta
	other.push(true, []byte("123456789甲乙丙"), 8)
	if other.size != 6 || !other.gap || string(other.chunks[0].data) != "乙丙" || !other.chunks[0].stderr {
		t.Fatal("最后一块要跳过不完整的字符，保留来源")
	}
}

func TestDeep83RuneAcrossPolls(t *testing.T) {
	var s stream
	var d delta
	raw := []byte("x甲y")
	s.append(raw[:3], Default())
	s.pull(&d, false, 8, false)
	if got := d.take(nil); got != "x" {
		t.Fatalf("半个字不能先交付，得到 %q", got)
	}
	s.append(raw[3:], Default())
	s.pull(&d, false, 8, true)
	if got := d.take(nil); got != "甲y" {
		t.Fatalf("后一批补足字符，得到 %q", got)
	}
}
