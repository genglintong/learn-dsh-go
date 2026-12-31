package launcher

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dsh-lesson/internal/plugin"
)

func TestDeep409VersionReply(t *testing.T) {
	dir := t.TempDir()
	const key = "@shop/quote@1.0.0"
	path := filepath.Join(dir, plugin.CompatibilityFile)
	var out, diag bytes.Buffer
	apply := func(action, version string, risk bool) error {
		out.Reset()
		diag.Reset()
		return (versionRequest{action, key, version, risk}).apply(t.Context(), dir, &out, &diag)
	}
	for _, v := range []versionRequest{{"allow-version", key, plugin.RuntimeVersion, false}, {"allow-version", key, "0.1.0", true}} {
		if apply(v.action, v.runtime, v.risk) == nil || out.Len() != 0 {
			t.Error("缺少风险同意或版本不符时，不能发成功回执")
		}
	}
	if e := apply("allow-version", plugin.RuntimeVersion, true); e != nil || !strings.Contains(diag.String(), "warning") || !strings.Contains(out.String(), "allowed "+key) {
		t.Fatal("应把风险写到诊断，把授权结果写到标准输出")
	}
	if e := apply("version-exemptions", "", false); e != nil {
		t.Fatal("读取豁免失败")
	}
	var listed map[string][]string
	if json.Unmarshal(out.Bytes(), &listed) != nil || !slices.Equal(listed[key], []string{plugin.RuntimeVersion}) {
		t.Error("授权后应能重新读到这一对版本")
	}
	if e := apply("revoke-version", plugin.RuntimeVersion, false); e != nil || !strings.Contains(out.String(), "revoked") || len(plugin.ReadCompatibility(dir).Exemptions) != 0 {
		t.Error("撤销不需要再次接受风险")
	}
	if os.WriteFile(path, []byte("{"), 0600) != nil {
		t.Fatal("准备坏文件失败")
	}
	if apply("version-exemptions", "", false) != nil || strings.TrimSpace(out.String()) != "{}" || diag.Len() == 0 {
		t.Error("列出仍可解析的部分并警告")
	}
	if apply("allow-version", plugin.RuntimeVersion, true) == nil || out.Len() != 0 {
		t.Error("格式错误时不能覆盖原来的规则")
	}
	if data, e := os.ReadFile(path); e != nil || string(data) != "{" {
		t.Error("原文件丢失")
	}
}
