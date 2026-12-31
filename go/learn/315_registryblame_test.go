package learn

import (
	"testing"
)

func Test315Blame(t *testing.T) {
	if !MirrorRetry("network", "git.example.org", "inspect git.example.org\nerror mirror") {
		t.Fatal("命令回显没有指明故障主机")
	}
	if MirrorRetry("network", "git.example.org", "error git.example.org") {
		t.Fatal("找错了负责方")
	}
	if MirrorRetry("integrity", "", "error mirror") {
		t.Fatal("校验失败不要自动换源")
	}
}
