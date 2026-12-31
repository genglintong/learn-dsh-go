package learn

import (
	"strings"
	"testing"
)

func Test348Upgrade(t *testing.T) {
	for _, q := range []struct {
		hot, fail, applied bool
		want               string
	}{{false, true, false, "校验 安装新版"}, {true, false, true, "校验 卸载旧版 安装新版"}, {true, true, false, "校验 卸载旧版 安装新版 恢复旧版"}, {true, true, true, "校验 卸载旧版 安装新版 卸载新版 恢复旧版"}} {
		if strings.Join(UpgradeSequence(q.hot, q.fail, q.applied), " ") != q.want {
			t.Fatal(q.want)
		}
	}
}
