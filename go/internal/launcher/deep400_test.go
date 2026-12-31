package launcher

import (
	"path/filepath"
	"testing"
)

func TestDeep400Defaults(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	literal := Row{"$dshDefault": "cwd", "caption": "保留"}
	values := []any{Row{"$dshDefault": "office"}, Row{"$dshDefault": "other"}, literal, "process.env.HOME"}
	data := Row{"default": Row{"$dshDefault": "cwd"}, "anyOf": values}
	got, ok := projectDefault(data, home, cwd).(Row)
	if !ok || got["default"] != cwd {
		t.Fatal("工作目录按本次调用展开")
	}
	list, ok := got["anyOf"].([]any)
	if !ok || len(list) != 4 || list[0] != filepath.Join(home, "office-kit", "outputs") {
		t.Fatal("文档目录属于当前配置根目录")
	}
	if list[1].(Row)["$dshDefault"] != "other" || list[2].(Row)["caption"] != "保留" || list[3] != "process.env.HOME" {
		t.Fatal("仅识别白名单内的单字段标记")
	}
}
