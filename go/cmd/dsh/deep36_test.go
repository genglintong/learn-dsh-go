package main

import (
	"dsh-lesson/internal/project"
	"testing"
)

func TestDeep36MountFilesForWorker(t *testing.T) {
	cfg := project.Defaults()
	r := &sdkRuntime{fileConfig: &cfg, observeFiles: true}
	lead := &sdkSession{runtime: r, directory: sdkDirectory{current: "lead"}}
	child := &sdkSession{runtime: r, directory: sdkDirectory{current: "child"}, child: &sdkChild{parent: lead}}
	a, b := lead.projectFiles(), child.projectFiles()
	if a.Store == nil || a.Store != b.Store {
		t.Error("两个写者要经同一把项目锁")
	}
	if a.Observed == nil || b.Observed == nil || a.Observed == b.Observed {
		t.Error("文件版本的观察记录必须分开")
	}
	if c := b.Current(); c.CWD != "child" || c.ReadOnly {
		t.Fatal("初始目录或权限不对")
	}
	lead.permissions.sandbox = sdkReadOnly
	if !b.Current().ReadOnly {
		t.Fatal("父级已经切为只读，子任务仍可写")
	}
	lead.permissions.sandbox = sdkFullAccess
	child.permissions.sandbox = sdkReadOnly
	if !b.Current().ReadOnly || a.Current().ReadOnly {
		t.Fatal("子任务也可以单独收紧权限")
	}
	r.observeFiles = false
	if child.projectFiles().Observed != nil {
		t.Fatal("没有配置时不启用已读策略")
	}
}
