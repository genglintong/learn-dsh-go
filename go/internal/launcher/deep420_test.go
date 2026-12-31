package launcher

import "testing"

func TestDeep420AdmitData(t *testing.T) {
	for _, row := range []Row{
		{"id": "tool-fs", "name": "@deepseek-ai/dsh-tool-fs", "config": Row{"read": true}, "disabled": false},
		{"id": "session-title", "disabled": true},
	} {
		if !dataPatch(row) {
			t.Fatal("应当保留名称断言、配置和显式开关")
		}
	}
	for _, row := range []Row{
		{"id": "other", "insert": []any{}},
		{"id": "other", "group": false},
		{"id": "other", "name": false},
		{"id": "other", "disabled": "false"},
		{"config": Row{}},
		{"id": "tool-fs", "config": Row{"read": []any{Row{"__jsExpr": "value"}}}},
		{"id": "tool-fs", "config": Row{"__proto__": Row{}}},
	} {
		if dataPatch(row) {
			t.Fatal("结构改动、错误的字段类型和嵌套表达式应在启动前拒绝")
		}
	}
}
