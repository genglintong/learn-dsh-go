package launcher

import "testing"

func TestDeep407VersionArgs(t *testing.T) {
	const key = "@shop/quote@1.0.0"
	for _, args := range [][]string{{"allow-version", key, "--dsh-version=2.0.0", "--accept-risk"}, {"allow-version", "--accept-risk", "--dsh-version", "2.0.0", key}} {
		got, e := parseVersion(args)
		if e != nil || got != (versionRequest{"allow-version", key, "2.0.0", true}) {
			t.Error("授权请求应保留作用域、版本和显式同意")
		}
	}
	for _, args := range [][]string{{"allow-version", key, "--accept-risk", "--accept-risk", "--dsh-version=2.0.0"}, {"revoke-version", key, "--dsh-version=2.0.0", "--accept-risk"}, {"version-exemptions", "extra"}, {"allow-version", key, "--dsh-version=2.0.0", "--dsh-version=2.0.0"}} {
		if _, e := parseVersion(args); e == nil {
			t.Error("损坏的内部命令不能当成可转发的外部命令")
		}
	}
	if v, e := parseVersion([]string{"why", "--dsh-version=2.0.0"}); e != nil || v.action != "" {
		t.Error("why 的参数由 pnpm 解释")
	}
	if v, e := parseVersion([]string{"version-exemptions"}); e != nil || v.action != "version-exemptions" {
		t.Error("列表命令无需包名和版本")
	}
}
