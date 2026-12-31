package plugin

import (
	"path/filepath"
	"testing"
)

func TestDeep318Workspace(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	must(t, e)
	cli := filepath.Join(root, "apps", "cli", "package.json")
	put(t, cli, `{"name":"cli"}`)
	target, e := OfficialTarget("shop", cli, "2.0.0")
	must(t, e)
	same(t, target, "shop@2.0.0")
	put(t, cli, `{"name":"@deepseek-ai/dsh","dependencies":{"box":"workspace:*"}}`)
	put(t, filepath.Join(root, "package.json"), `{"name":"@deepseek-ai/dsh-root"}`)
	for _, group := range []string{"shop", "more"} {
		dir := filepath.Join(root, "packages", group, "shop")
		put(t, filepath.Join(dir, "package.json"), `{"name":"shop","version":"2.0.0","main":"main.js","dsh":{"bundle":{"patch":"active.yml"}}}`)
		put(t, filepath.Join(dir, "main.js"), "")
		_, e = OfficialTarget("shop", cli, "2.0.0")
		same(t, e, ErrUnavailable)
		put(t, filepath.Join(dir, "active.yml"), "[]")
		target, e = OfficialTarget("shop", cli, "2.0.0")
		if group == "shop" {
			must(t, e)
			same(t, target, "link:"+dir)
		} else {
			same(t, e, ErrUnavailable)
		}
	}
}
