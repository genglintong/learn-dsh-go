package main

import "testing"

func TestDeep423IndependentFields(t *testing.T) {
	files := fileToolSettings{}
	change := func(row map[string]any, off bool, key string) {
		t.Helper()
		if !files.apply(row) || files.disabled != off || len(files.config) != 1 || files.config[key] != true {
			t.Fatalf("独立保留开关并整体替换配置。预期禁用=%t，配置只含 %s", off, key)
		}
	}
	change(map[string]any{"id": "tool-fs", "disabled": true, "config": map[string]any{"read": true}}, true, "read")
	change(map[string]any{"id": "tool-fs", "config": map[string]any{"write": true}}, true, "write")
	change(map[string]any{"id": "tool-fs", "disabled": false}, false, "write")
	for _, bad := range []map[string]any{
		{"id": "tool-fs"}, {"id": "tool-fs", "disabled": "false"}, {"id": "tool-fs", "config": true},
		{"id": "tool-fs", "config": map[string]any{}, "unknown": true},
	} {
		if files.apply(bad) {
			t.Fatal("无效字段不应被当作有效配置")
		}
	}
}
