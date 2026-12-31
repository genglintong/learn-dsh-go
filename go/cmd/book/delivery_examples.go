package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"dsh-lesson/learn"
)

func (d *example) deliveryExample(mode string) error {
	modes := map[string][]string{
		"logscope": {"off", "grant", "port", "path", "star"},
		"logbatch": {"one", "edge", "none", "full"},
		"logack":   {"older", "other", "before", "empty"},
		"packages": {"unique", "versions", "off", "only"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown delivery mode")
	}
	switch d.Sample {
	case "logscope":
		d.logscopeExample(mode)
	case "logbatch":
		d.logbatchExample(mode)
	case "logack":
		d.logackExample(mode)
	case "packages":
		d.packagesExample(mode)
	}
	return nil
}

func (d *example) logscopeExample(mode string) {
	base := "https://shop.example:8443"
	endpoint := base + "/v1/messages"
	var allowed []string
	switch mode {
	case "grant":
		allowed = []string{base}
	case "port":
		allowed = []string{"https://shop.example:443"}
	case "path":
		allowed = []string{base + "/v1"}
	case "star":
		allowed = []string{"*"}
	}
	d.Input = fmt.Sprintf("模型地址 %s · 宿主授权 %v", endpoint, allowed)
	d.add("request", "先认清接收者", "prepareRequestExtensions", "url.Parse(endpoint)", "附带字段与模型输入走同一次请求。应用必须先知道实际请求要发往哪里，才能判断附加数据能否同行。", endpoint)
	d.add("origin", "取出源再比较", "wireHeader", "origin := u.Scheme", "日志字段里可能包含工作目录和工具结果。课程在原版开关外增加了宿主授权，逐项核对协议、主机和端口。", base)
	decision := "不附带"
	if learn.AllowLog(endpoint, allowed) {
		decision = "允许附带"
	}
	d.add("grant", "决定是否准备日志", "SessionLogDeepSeekService", "strings.EqualFold(origin, item)", "空集合和星号都不会获得权限。即使这里拒绝附加字段，普通对话仍会按主模型的配置请求。", decision)
}

func (d *example) logbatchExample(mode string) {
	limit := map[string]int{"one": 31, "edge": 32, "none": 24, "full": 39}[mode]
	sizes := []int{4, 5, 6}
	d.Input = fmt.Sprintf("序号 9 开始 · 固定 20 · 事件 %v · 上限 %d 字节", sizes, limit)
	d.add("events", "先取连续事件", "wireEvent", "for i, size := range sizes", "日志里每个事件都保留原来序号。遇到放不下的那条就停，否则接收方无法判断中间发生了什么。", fmt.Sprintf("事件长度 %v", sizes))
	d.add("separator", "别忘数组里的逗号", "jsonBytes", "if i > 0", "预算包括包住事件数组的字段。第一条事件前没有逗号，加第二条时要多计一个字节。", "第一条含序号 25 字节 · 前两条暂不计序号 30 字节")
	n := learn.LogPrefix(9, 20, limit, sizes)
	d.add("digits", "试放时更新末尾序号", "candidateBytes", "digits := len(strconv.Itoa", "序号从九变成十时要换成两位。三条候选前缀的总长度是 25、32 和 39 字节。", fmt.Sprintf("%d 条", n))
}

func (d *example) logackExample(mode string) {
	a := []learn.LogAck{{Scope: "pen", Format: 4, At: 10, Through: 9}}
	switch mode {
	case "older":
		a = append(a, learn.LogAck{Scope: "pen", Format: 4, At: 19, Through: 18}, learn.LogAck{Scope: "pen", Format: 4, At: 20, Through: 9})
	case "other":
		a = append(a, learn.LogAck{Scope: "child", Format: 4, At: 22, Through: 21})
	case "before":
		a = append(a, learn.LogAck{Scope: "pen", Format: 3, At: 22, Through: 21})
	case "empty":
		a = nil
	}
	d.Input = fmt.Sprintf("当前 pen · 格式 4 · 回执 %v", a)
	d.add("ack", "区分发送与确认", "extensions.accept", "through := -1", "原版在收到成功状态后执行确认回调。尚未收到成功状态时，不能按已经发出的字节猜一个进度。", fmt.Sprintf("读到 %d 条回执", len(a)))
	d.add("scope", "只认自己的回执", "acceptedThrough", "ack.Scope != scope", "分支可以继承父会话事件，升级可以带来旧格式记录。先核对这两项，再使用回执指向的序号。", "只接受 pen · 格式 4")
	result := "尚未确认"
	if seq := learn.ConfirmedLog("pen", 4, a); seq >= 0 {
		result = fmt.Sprintf("确认到 %d", seq)
	}
	d.add("advance", "取最远确认位置", "throughSeq", "through = max(through, ack.Through)", "先返回的请求可能已经带走更多事件。后返回的旧请求仍有一条回执，不能让发送进度倒退。", result)
}

func (d *example) packagesExample(mode string) {
	entry := func(name, version, dir string, active bool) learn.PluginEntry {
		return learn.PluginEntry{ID: learn.PluginID{Name: name, Version: version}, Directory: dir, Active: active}
	}
	enabled := mode != "off"
	items := []learn.PluginEntry{entry("read", "1", "a", enabled), entry("read", "1", "b", enabled), entry("ask", "", "c", enabled && mode != "only"), entry("read", "2", "d", mode == "versions")}
	d.Input = fmt.Sprintf("四个注册位置 · 开启读取 %t · 开启提问 %t", enabled, items[2].Active)
	d.add("active", "只看已激活条目", "activeEntries", "!e.Active", "一个插件可以安装在多个目录，也可能已经禁用。只取当前运行的条目，安装过并不足以入选。", fmt.Sprintf("已登记 %d 项", len(items)))
	d.add("identity", "提取可比较的身份", "identityFromManifest", "seen[e.ID] = true", "用包名和版本共同构造 Go 的 map 键。这样不会传目录，也不会把不同版本当成同一项。", "read 的同一版本在 a 和 b 各安装一次")
	var labels []string
	for _, id := range learn.ActivePackages(items) {
		label := id.Name
		if id.Version != "" {
			label += "@" + id.Version
		}
		labels = append(labels, label)
	}
	result := strings.Join(labels, " · ")
	if result == "" {
		result = "空清单"
	}
	d.add("stable", "让顺序与安装顺序无关", "collectActivePluginPackages", "slices.SortFunc(ids", "先按名称比较，同名再看版本。相同的一组插件无论按什么顺序启动，输出都一致。", result)
}
