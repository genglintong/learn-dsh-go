package main

import "testing"

func TestDeep424MountTools(t *testing.T) {
	empty, err := (fileToolSettings{}).resolve()
	if err != nil || empty != nil {
		t.Fatal("未提供配置要保留最小 SDK 的默认分支")
	}
	off, err := (fileToolSettings{disabled: true}).resolve()
	if err != nil || off == nil || off.Read || off.ReadImage || off.Write || off.Edit || off.ApplyPatch {
		t.Fatal("关闭整个插件应明确关闭全部五个工具，不能回退到 read_image")
	}
	all, err := (fileToolSettings{config: map[string]any{}}).resolve()
	if err != nil || all == nil || !all.Read || !all.ReadImage || !all.Write || !all.Edit || !all.ApplyPatch {
		t.Fatal("显式空配置应使用插件自身的默认开关")
	}
	cfg, err := (fileToolSettings{config: map[string]any{"edit": false}}).resolve()
	if err != nil || cfg == nil || cfg.Edit || cfg.ApplyPatch || !cfg.Write {
		t.Fatal("未显式填写 applyPatch 时跟随 edit，write 保持独立")
	}
	if _, err := (fileToolSettings{config: map[string]any{"edit": "false"}}).resolve(); err == nil {
		t.Fatal("不能用字符串代替布尔值")
	}
}
