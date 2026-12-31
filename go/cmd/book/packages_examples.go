package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) packageOpsExample(mode string) error {
	modes := map[string][]string{
		"lookupanswer":   {"single", "array", "empty"},
		"versionqueue":   {"reverse", "one", "all"},
		"outputtail":     {"full", "trim", "tiny"},
		"runrecord":      {"active", "invalid", "clear", "none"},
		"lockbackup":     {"absent", "empty", "same"},
		"installedid":    {"added", "retry", "ambiguous"},
		"confirmrelease": {"match", "mismatch", "missing"},
		"treefix":        {"lock", "new", "empty"},
		"commitpoint":    {"before", "ready", "bad"},
		"cancelreceipt":  {"cleaning", "done", "late", "gone"},
		"restoreversion": {"hot", "early", "cold"},
		"packagecounter": {"restart", "disabled", "failed"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown packages mode")
	}
	switch d.Sample {
	case "lookupanswer":
		d.lookupanswerExample(mode)
	case "versionqueue":
		d.versionqueueExample(mode)
	case "outputtail":
		d.outputtailExample(mode)
	case "runrecord":
		d.runrecordExample(mode)
	case "lockbackup":
		d.lockbackupExample(mode)
	case "installedid":
		d.installedidExample(mode)
	case "confirmrelease":
		d.confirmreleaseExample(mode)
	case "treefix":
		d.treefixExample(mode)
	case "commitpoint":
		d.commitpointExample(mode)
	case "cancelreceipt":
		d.cancelreceiptExample(mode)
	case "restoreversion":
		d.restoreversionExample(mode)
	case "packagecounter":
		d.packagecounterExample(mode)
	}
	return nil
}

func (d *example) lookupanswerExample(mode string) {
	replies := []string{"1.0.0"}
	if mode == "array" {
		replies = append(replies, "1.2.0")
	} else if mode == "empty" {
		replies = nil
	}
	d.Input = fmt.Sprintf("查询 fruit，得到 %v", replies)
	last, ok := learn.LastAnswer(replies)
	if !ok {
		last = "无候选"
	}
	d.add("request", "取结构化输出", "viewProfilePackage", "func LastAnswer", "向工具索要名称和版本，先把回显和错误说明排除。演示只留下各个对象里的版本字符串。", d.Input)
	d.add("size", "检查结果数量", "askRegistries", "len(replies) == 0", "有些客户端会返回数组。先处理空数组，避免访问不存在的元素，也不要拿前一次的值充数。", fmt.Sprintf("%d 个候选", len(replies)))
	d.add("pick", "读取最后一项", "latest", "replies[len(replies)-1]", "这里沿用查询方给出的匹配顺序，不对范围查询结果重新排序。尾项本身也必须能被解释。", last)
}

func (d *example) versionqueueExample(mode string) {
	total, limit := 4, 2
	if mode == "one" {
		limit = 1
	} else if mode == "all" {
		total = 2
	}
	d.Input = fmt.Sprintf("共有 %d 个新版，最多查 %d 项", total, limit)
	done := []learn.LookupResult{{Index: 1, Name: "2"}, {Index: 0, Name: "3"}}
	slots, n := learn.DetailSlots(total, limit, done)
	d.add("cut", "先裁候选数", "newerVersions", "count := min", "版本列表已经按新旧排序。决定只看前几个，再发出详情查询，避免为看不见的行发请求。", d.Input)
	d.add("wait", "为每个候选预留位置", "mapConcurrent", "entries := make", "详情查询返回时携带原先的序号。序号超出本轮范围的回复不能挤走已经分配的位置。", fmt.Sprintf("预留 %d 个结果位置", len(slots)))
	d.add("emit", "按原来的位置交付", "omitted", "entries[r.Index]", "即使旧一点的版本先完成，列表第一项仍应是最新版本。未查询的数量从原始列表长度计算。", fmt.Sprintf("%s，另有 %d 项", strings.Join(slots, " → "), n))
}

func (d *example) outputtailExample(mode string) {
	n := 6
	if mode == "trim" {
		n = 4
	} else if mode == "tiny" {
		n = 1
	}
	d.Input = fmt.Sprintf("分三次收到 ab、cde、f，最多留 %d 字节", n)
	b, cut := learn.LogSuffix(n, "ab", "cde", "f")
	d.add("room", "计算缓冲区的上限", "output", "data = append(data", "输出的分块由操作系统决定。同样一行可能分多次到达，不能只记住最后一次读取的内容。", d.Input)
	d.add("time", "收到每次输出", "armIdle", "for _, part := range parts", "真实运行时还把输出当作仍有进展的证据，收到一个新块就可以重新开始计算静默时长。", fmt.Sprintf("发生过截断 %t", cut))
	d.add("finish", "排空并留下末尾", "drainWithin", "data = data[len(data)", "读完末尾的短片段再判断内容。真实管理器在内部判断失败类型，对外只交付诊断类别。", string(b))
}

func (d *example) runrecordExample(mode string) {
	found, valid, alive := mode != "none", mode != "invalid", mode == "active"
	d.Input = fmt.Sprintf("标记存在 %t", found)
	out := learn.GuardRun(found, valid, alive)
	d.add("record", "查找运行记录", "recordRun", "if !found", "安装进程与管理它的宿主可能先后退出。记录关联到指定配置，避免另一份配置受到影响。", d.Input)
	d.add("check", "验证标记内容", "activeRecordedRun", "if !valid", "存在但无法解释的记录要保留，给管理员核实的机会。不要将解析失败直接等同于进程已退出。", fmt.Sprintf("发现合法记录 %t", found && valid))
	d.add("observe", "只观察旧进程", "treeAlive", "if alive", "仅在已经确认旧进程结束时清除记录。进程号可能被复用，不能依据文件里的数字发送终止信号。", out)
}

func (d *example) lockbackupExample(mode string) {
	saved, current := "", "new"
	var before *string
	if mode == "empty" {
		before = &saved
	} else if mode == "same" {
		before = &current
	}
	d.Input = fmt.Sprintf("原来有锁文件 %t，操作后内容 new", before != nil)
	value := "不存在"
	if before != nil {
		value = fmt.Sprintf("原先 %d 字节", len(*before))
	}
	out := learn.RestoreAction(before, &current)
	d.add("scope", "选中需要恢复的文件", "RESTORED_FILES", "func RestoreAction", "本步只查看软件包锁文件。真实操作还会备份清单，单独决定过的构建许可留在另外一份文件里。", d.Input)
	d.add("snapshot", "保留有无信息", "readRestoredFiles", "before == nil", "空内容用指向空字符串的指针表示，没有文件才用空指针，这样旧状态包含的信息才足够恢复。", value)
	d.add("restore", "恢复到上一次状态", "restoreFiles", "*after != *before", "存在过的内容按原文恢复，新生成的文件按需清理。没有发生变化时避免额外写入。", out)
}

func (d *example) installedidExample(mode string) {
	old := map[string]string{"pear": "1"}
	next := map[string]string{"pear": "1", "fruit": "2"}
	if mode == "retry" {
		delete(next, "fruit")
	} else if mode == "ambiguous" {
		next["pear"] = "2"
	}
	d.Input = fmt.Sprintf("原清单 %v，操作后 %v", old, next)
	out := learn.ChangedDependency(old, next, "pear")
	if out == "" {
		out = "拒绝猜测"
	}
	d.add("before", "记住操作前状态", "specPackageName", "func ChangedDependency", "保存原清单和从说明中推断的包名。实际更改有迹可循时，先以文件里能读到的结果为准。", d.Input)
	d.add("find", "检查直接依赖变化", "installed", "prior, ok := old", "逐个检查操作后的键，记录新加入或版本值变化的依赖。没有差异才尝试确认同一版本是否重装。", fmt.Sprintf("新清单 %d 个直接依赖", len(next)))
	d.add("only", "要求唯一目标", "target", "if len(changes) == 1", "多个候选时无法保证接下来启用的是用户想要的包，不应该依赖映射的遍历顺序来挑选。", out)
}

func (d *example) confirmreleaseExample(mode string) {
	got := "2.0.0"
	if mode == "mismatch" {
		got = "1.0.0"
	}
	bundle := mode != "missing"
	d.Input = fmt.Sprintf("目标 fruit 2.0.0，实际 fruit %s", got)
	out := learn.ExpectedRelease("fruit", "2.0.0", "fruit", got, bundle)
	d.add("ask", "记录预期版本", "namedSpecManifest", "func ExpectedRelease", "安装之前先用清单判断是否值得继续，保留当前请求指定的具体版本，待进程退出再核对。", "预检 fruit 2.0.0")
	d.add("actual", "比较真正落盘的内容", "expected", "name != actual", "包管理器成功退出只能说明子命令执行完毕。最终清单里的包名和版本还需要再次检查。", d.Input)
	d.add("inside", "逐层检查插件声明", "bundleComponentManifests", "if !bundle", "拿到正确的包也可能只是普通依赖。确认声明后，宿主还要读取补丁和内部的组件要求。", out)
}

func (d *example) treefixExample(mode string) {
	lock := mode != "new"
	d.Input = "安装后的检查失败，清单已经恢复"
	desc := "原来有锁"
	if mode == "empty" {
		desc = "原来有空锁"
	} else if !lock {
		desc = "原来没有锁"
	}
	arg := learn.RepairOption(lock)
	d.add("reject", "先恢复文件", "warnings", "func RepairOption", "必须在旧清单恢复之后再启动修复命令，否则修复程序仍会尝试安装刚刚被拒绝的依赖。", d.Input)
	d.add("choose", "查看原先的锁状态", "hadLockfile", "if hadLock", "用原先是否有文件决定重建参数，旧锁即使为空也表示它存在，能否使用要看命令的退出结果。", desc)
	d.add("run", "生成本轮重建参数", "restoration", "return \"--config.lockfile=false\"", "真实宿主要核对这条命令能否完成。这个小实验只检查传入参数，安装原本的失败状态仍要保留。", arg)
}

func (d *example) commitpointExample(mode string) {
	cancelled, verified := mode == "before", mode != "bad"
	d.Input = fmt.Sprintf("收到取消 %t，核对通过 %t", cancelled, verified)
	out := "回到原状"
	if learn.StartApplying(cancelled, verified) {
		out = "进入应用"
	}
	d.add("control", "读本次请求的控制状态", "InstallControl", "if cancelled", "把取消指向具体的一次安装。其他请求仍可继续，不需要因为同一份配置就一起中断。", d.Input)
	d.add("verify", "查验真实文件", "compatibility", "if !verified", "包清单和它声明的补丁都必须核对。最后一个检查完成时，还可能有用户取消刚刚到达。", fmt.Sprintf("核对通过 %t", verified))
	d.add("apply", "做出唯一决定", "phase", "return true", "把最后一次读取取消状态和进入应用放进同一段受保护操作，避免另一个请求同时得到相反答复。", out)
}

func (d *example) cancelreceiptExample(mode string) {
	present, applying, settled := mode != "gone", mode == "late", mode == "done"
	d.Input = fmt.Sprintf("找到请求 %t，开始应用 %t", present, applying)
	out := learn.StopInstall(present, applying, settled)
	d.add("find", "找到同一次安装", "waitForInstall", "if !present", "等待与取消使用同一个请求编号。已经清理掉的任务不会再被启动，后来的查询只能得到空结果。", d.Input)
	d.add("tooLate", "检查能否停止", "cancelInstall", "if applying", "安装结果切换到应用阶段以后，再打断可能让配置与实际条目不一致，应该明确告知为时已晚。", fmt.Sprintf("仍能取消 %t", present && !applying))
	d.add("done", "等到文件清理结束", "control", "if !settled", "发出信号只能说明正在停止。清理临时状态和释放写锁完成之后，调用方才能开始下一次尝试。", out)
}

func (d *example) restoreversionExample(mode string) {
	hot := mode != "cold"
	applied := mode == "hot"
	d.Input = fmt.Sprintf("有热更新 %t，新版已进入应用 %t", hot, applied)
	out := learn.UpgradeSequence(hot, true, applied)
	d.add("check", "先校验新版", "updateBundle", "steps := []string", "先确认新版本可用、来源符合原包的限制。应该尽量在旧版本仍正常工作时发现这些问题。", d.Input)
	d.add("remove", "确定是否需要先停旧版", "removeBundle", "if hot {", "有热更新时旧实例可能还占着模块，先完成移除，再安装新版。普通冷启动沿用另一条更新路径。", fmt.Sprintf("卸载旧版 %t", hot))
	d.add("restore", "看失败发生在哪个阶段", "restore", "if appliedStage", "新版若已经装入，只是启动失败，先清除这份新版再恢复旧版。两个操作的结果要独立记录。", strings.Join(out, " → "))
}

func (d *example) packagecounterExample(mode string) {
	ok := mode != "failed"
	on := mode != "disabled"
	d.Input = "第一个来源中断，第二次请求同一个库存包"
	out := learn.InstallOutcome(ok, on, false)
	d.add("restore", "回到第一次安装之前", "registryPlan", "func InstallOutcome", "第一个来源已经改过了清单。换源前恢复原内容，第二次运行就能以相同的输入开始。", d.Input)
	d.add("retry", "核对第二次尝试", "attributeFailure", "if !installed", "故障属于软件源且还有候补时才会进行第二次尝试。尝试结束后再核对实际包名和版本。", fmt.Sprintf("安装通过 %t", ok))
	d.add("select", "区分安装与选择", "selectBundle", "if !enable", "即使安装成功，也要遵守用户是否想立即启用的选择。没有热更新服务时，重启后再核实实际实例。", out)
}
