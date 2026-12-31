package learn

import "testing"

func Test407ReadVersionArgs(t *testing.T) {
	const key = "@shop/quote@1.0.0"
	for _, words := range [][]string{{key, "--dsh-version", "2.0.0", "--accept-risk"}, {"--accept-risk", "--dsh-version=2.0.0", key}} {
		v, ok := ReadVersionArgs("allow-version", words)
		if !ok || v != (VersionArgs{key, "2.0.0", true}) {
			t.Error("名称里的 @ 必须原样保留，选项顺序不改变结果")
		}
	}
	for _, words := range [][]string{{key, "--dsh-version"}, {key, key, "--dsh-version=2.0.0"}, {key, "--dsh-version=", "--dsh-version=2.0.0"}, {key, "--dsh-version=2.0.0", "--accept-risk", "--accept-risk"}, {key, "--dsh-version=2.0.0", "--dsh-version", "2.0.0"}} {
		if _, ok := ReadVersionArgs("allow-version", words); ok {
			t.Error("重复、缺值和空值都要在调用写入层前报错")
		}
	}
	if _, ok := ReadVersionArgs("revoke-version", []string{key, "--dsh-version=2.0.0", "--accept-risk"}); ok {
		t.Error("撤销不能接收风险开关")
	}
	if v, ok := ReadVersionArgs("allow-version", []string{key, "--dsh-version=2.0.0"}); !ok || v.Risk {
		t.Error("允许进入下一层校验，解析器不能替人同意风险")
	}
}
