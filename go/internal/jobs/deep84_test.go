package jobs

import "testing"

func TestDeep84Take(t *testing.T) {
	var d delta
	d.push(false, []byte("first"), 64)
	if d.take(nil) != "first" || d.take(nil) != "" {
		t.Fatal("同一批输出只能交付一次")
	}
	d.push(true, []byte("fee"), 64)
	d.push(false, []byte("end\n"), 64)
	if d.take(nil) != "end\n[stderr]\nfee" || d.total != 12 || d.size != 0 {
		t.Fatal("读取按通道归类，重置未读数，累计数保留")
	}
	d.push(false, []byte("123456"), 3)
	if got := d.take([]string{"out.log", "err.log"}); got != "456\n[some output was dropped from memory; full output: out.log, err.log]" {
		t.Errorf("有缺口时给出完整文件的路径，得到 %q", got)
	}
	if d.gap || d.take(nil) != "" {
		t.Error("前一次的缺口不能重复报告")
	}
}
