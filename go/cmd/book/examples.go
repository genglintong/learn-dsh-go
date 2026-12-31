package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/learn"
)

// Steps for these chapters describe observations at the teaching boundary.
// They are not additional wire events. Every upstream link comes from the
// corresponding chapter, checked against the same commit by compare:book.
type example struct {
	replay
	chapter *page
}

func (d *example) add(stage, title, ref, anchor, note, value string) {
	d.Events = append(d.Events, point{
		Event: harness.Event{Seq: len(d.Events) + 1, Type: stage, Text: value},
		Label: title, Chapter: d.chapter.URL, Original: d.chapter.Original[ref], Symbol: ref,
		anchor: anchor, File: d.Source, Note: note,
	})
}
func (c *catalog) example(ctx context.Context, q url.Values) (replay, error) {
	key := q.Get("case")
	var doc *page
	for _, p := range c.Pages {
		if p.Example != "" && p.Sample == key {
			doc = p
			break
		}
	}
	if doc == nil {
		return replay{}, fmt.Errorf("unknown sample")
	}
	d := example{replay: replay{Sample: key, Source: "/go/learn/" + doc.Example + ".go", Detail: "本机 Go 参考实现的观察点。步骤名称仅用于讲解。"}, chapter: doc}
	var err error
	switch key {
	case "ask":
		err = d.ask(ctx)
	case "history":
		err = d.history(ctx)
	case "trace":
		err = d.trace(ctx)
	case "edit":
		err = d.edit()
	case "store", "audit", "window":
		err = d.storage(ctx, q)
	case "http":
		err = d.http(ctx)
	case "stream":
		err = d.stream()
	case "rpc":
		err = d.rpc()
	case "sdk":
		err = d.sdk()
	case "spawn":
		err = d.spawn(ctx)
	case "delivery":
		err = d.delivery(ctx)
	case "cart":
		err = d.cart(ctx, q.Get("verdict"))
	case "roster", "wake", "followup", "interrupt":
		err = d.controls(ctx, q.Get("mode"))
	case "verdict", "redact", "hints", "propose", "stopping", "residency":
		err = d.hookExample(q.Get("mode"))

	case "roots", "siblings", "budget", "touched", "refresh", "visible":
		err = d.instructionExample(q.Get("mode"))

	case "front", "winner", "gesture", "lookup", "catalogue", "rescan":
		err = d.skillExample(q.Get("mode"))

	case "argv", "exitcode", "record", "sample", "card", "locate":
		err = d.searchExample(q.Get("mode"))

	case "locator", "expire", "units", "ends", "footer", "reopen":
		err = d.spillExample(q.Get("mode"))

	case "teamflag", "claim", "blockers", "scopes", "taskpage", "shared":
		err = d.boardExample(q.Get("mode"))

	case "jobslot", "handoff", "jobtail", "jobcursor", "jobnotice", "jobreopen":
		err = d.jobExample(q.Get("mode"))

	case "toolclock", "ticks", "burst":
		err = d.clockExample(q.Get("mode"), q.Get("cancel"))

	case "rpcpair", "mcpcursor", "toolname", "mcpload", "blobview", "mcpschema", "mcpstream", "reconnect":
		err = d.mcpExample(q.Get("mode"))

	case "webroute", "webhop", "textcap", "webvisible", "queries", "rankmix", "webquote", "webslot":
		err = d.webExample(q.Get("mode"))

	case "firstprompt", "shorttitle", "titleframe", "titleanswer":
		err = d.titleExample(q.Get("mode"))

	case "logscope", "logbatch", "logack", "packages":
		err = d.deliveryExample(q.Get("mode"))

	case "depth", "agentpath", "treeslot", "preorder", "stopbranch", "forkowner":
		err = d.nestedExample(q.Get("mode"))

	case "twosources", "readtail", "familytrace", "surfaceorder", "causechain", "extracttext", "querycost", "mirrorindex", "hitwindow", "bestmatch", "pagebound":
		err = d.queryExample(q.Get("mode"))

	case "shellscope", "shellenv", "readyproof", "shellquote", "shellfooter", "shellresult":
		err = d.powerShellExample(q.Get("mode"))

	case "slashline", "cmdscope", "queryroute", "cmdpair", "feedback", "cmdreceipt":
		err = d.commandsExample(q.Get("mode"))

	case "viewblocks", "toolpairs", "mdfence", "argorder", "exporthead", "rawprefix", "exporttree", "assetkey", "zipfinish":
		err = d.exportsExample(q.Get("mode"))

	case "ptcroot", "ptctype", "ptccopy", "ptcretain", "ptcfreeze", "ptclimit", "ptcready", "ptcvalue", "ptcbytes", "ptcimage", "ptcstop", "ptcreplay":
		err = d.programsExample(q.Get("mode"))

	case "flowinput", "flowmeta", "flowreturn", "flowclip", "flowslots", "flowquota", "flowlane", "flowshape", "flowunion", "flowroute", "flowcommit", "flowguard", "flowjob", "flowonce":
		err = d.workflowsExample(q.Get("mode"))

	case "watchoffset", "watchtail", "watchbudget", "watchscope", "watchevent", "watchremove":
		err = d.observationsExample(q.Get("mode"))

	case "storename", "storeowner", "storecommit", "storestamp", "storeseed", "storebad", "storebatch", "storeundo", "storeclose":
		err = d.storageExample(q.Get("mode"))

	case "rowstamp", "sameborn", "publiccut", "oldcaption", "overlap", "rowresume", "poisonrow", "lastseed", "resumemark", "retrybill", "sectionstate", "cacheclock":
		err = d.projectionExample(q.Get("mode"))

	case "slotname", "wirevalue", "payorder", "targetsite", "authpick", "recordcopy", "flowowner", "authcommit", "authproof", "shellnames":
		err = d.authorizationExample(q.Get("mode"))

	case "serviceorigin", "returnport", "fieldscope", "replylayers", "onebrowser", "smallerclock", "browserpath", "callbackgate", "devicecycle", "profileonce", "exactwallet", "noticeroute", "grantturn", "watchpriority", "revokebackoff", "hostsession":
		err = d.accountExample(q.Get("mode"))

	case "listingpath", "firstrow", "modelinputs", "clientgate", "modellabel", "modellayer", "modeloverride", "offered", "listscope", "listwait", "latecatalog", "accountoptions", "accountsend", "modelpicker", "fileowner", "toolroute", "accountfailure", "signouttask":
		err = d.directoryExample(q.Get("mode"))

	case "catalogentry", "replacecatalog", "followlisting", "absentkey", "catalogoffer", "modellimit", "disabledroute", "catalogwindow", "defaultmarker":
		err = d.officialExample(q.Get("mode"))

	case "patchorder", "editaddress", "inherited", "literalpatch", "resetpatch", "ownentry", "lockowner", "lockrelease", "patchguard", "reactivate", "savedefault", "saveticket", "picker", "loginmodel", "choiceroute", "nextadapter", "choicereplay", "answerroute":
		err = d.profileExample(q.Get("mode"))

	case "livefields", "formlayers", "formdefaults", "secretslots", "formmerge", "slotindex", "resetfield", "coldfields", "formcheck", "autopage", "formversion", "staleform", "legacyform", "formremote":
		err = d.settingsExample(q.Get("mode"))

	case "presetshape", "presetstate", "presetlabel", "presetorder", "presetchoice", "presetservice", "presetready", "presetlease", "presetretire", "presetchild", "presetevent", "presetswitch", "presetview", "presettools", "presetprompt", "presetresume":
		err = d.presetsExample(q.Get("mode"))

	case "pluginmention", "pluginrefs", "pluginrecall", "pluginaddress", "pluginorigin", "plugindep", "registryurl", "registryplan", "installfault", "registryblame", "nextrelease", "updateorigin", "officialtarget", "blockedbuild", "pendingbuild", "builddecision":
		err = d.pluginsExample(q.Get("mode"))

	case "bundlecatalog", "bundlerows", "patchaddress", "togglepatch", "hostplatform", "releasewindow", "pluginengine", "exactpair", "policyhealth", "grantversion", "selectbundle", "applychange", "stopprofile", "operationname", "pluginrequest", "pluginround":
		err = d.pluginhostExample(q.Get("mode"))

	case "lookupanswer", "versionqueue", "outputtail", "runrecord", "lockbackup", "installedid", "confirmrelease", "treefix", "commitpoint", "cancelreceipt", "restoreversion", "packagecounter":
		err = d.packageOpsExample(q.Get("mode"))

	case "checkaccess", "pluginpage", "toolview", "twoerrors", "nextaction", "storedesk":
		err = d.plugintoolExample(q.Get("mode"))

	case "stocklive", "filemark", "keepsample", "watchroot", "onechange", "reloadqueue", "importwalk", "fiberowner", "holdmodule", "updatecycle", "manifestwalk", "mappedmove", "profilestamp", "preparesource", "swapattempt", "recoverbatch":
		err = d.hmrExample(q.Get("mode"))

	case "oneshot", "jsonflag", "taskwords", "taskpipe", "policytext", "freshcontext", "grantroot", "adopt", "runwindow", "livedelta", "callinput", "answertext", "retrytotal", "utf8budget", "boundtree", "linebudget", "runexit", "startupfail":
		err = d.headlessExample(q.Get("mode"))
	case "argprefix", "dumpchoice", "profileleaf", "bundleorder", "swapback", "layerread", "layerstack", "pluginurl", "changeset", "originruns", "pathdefault", "filestack", "configref", "dormant", "patchscope", "schemaexit", "plugintail", "versionargs", "manageinit", "versionreply", "localarg", "installspecs", "precheck", "livetail", "hostlookup", "layerselect", "activateall", "installend", "appshape", "wholelayer", "bootdata", "slotdelta", "fixedhome", "flagrow", "mountedfiles", "missingwrite", "listingid", "loadmemory", "liveclass", "secondlook", "inflight", "rootpath", "errorticket", "acphello", "acpdir", "acpkey", "acppage", "acpblocks", "acpchoice", "acpmount", "acpreply", "acpfeed", "acpdrain", "appsection", "appskills", "apptime", "appzone", "appschema", "apptypes", "appinspect", "apppresent":
		err = d.launcherExample(q.Get("mode"))

	case "checklist", "turnscope", "excerpt", "keyorder", "streak", "twoclocks":
		err = d.todoExample(q.Get("mode"))

	case "relay", "reclaim", "prefix", "worker", "outcome", "lease":
		err = d.incidentExample(q.Get("mode"))
	case "page", "literal", "publish", "observe", "match", "preview", "commit":
		err = d.projectExample(q.Get("mode"))
	case "tree":
		err = d.tree(q.Get("result"))
	default:
		err = errors.New("unknown example")
	}
	return d.replay, err
}
func (d *example) ask(ctx context.Context) error {
	d.Input = "Ask · 3 次尝试"
	calls := 0
	fake := func(_ context.Context, s string) (string, error) { calls++; return s, nil }
	if _, err := learn.Ask(ctx, fake, "  "); !errors.Is(err, learn.ErrBlank) {
		return errors.New("blank prompt")
	}
	d.add("checkPrompt", "拦下空白", "send", "strings.TrimSpace", "输入两个空格。Go 入口先检查内容。原版 send 接收结构化消息，允许的输入形状不同。", fmt.Sprintf("calls = %d", calls))
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := learn.Ask(cancelled, fake, "hi"); !errors.Is(err, context.Canceled) {
		return errors.New("cancelled")
	}
	d.add("ctx.Err", "中途取消", "signal.throwIfAborted", "return ctx.Err()", "这次有内容，但发送前已经取消。副作用计数应该保持多少？", fmt.Sprintf("calls = %d", calls))
	got, err := learn.Ask(ctx, fake, " 你好 ")
	if err != nil {
		return err
	}
	d.add("model", "原样交付", "llm.stream", "return model(ctx, prompt)", "合法请求终于进入模型，检查空白时用的裁剪结果没有覆盖原输入。", fmt.Sprintf("%q", got))
	d.add("calls", "核对副作用", "llm.stream", "if err := checkPrompt", "三次尝试，只有最后一次产生了调用。返回值正确与副作用次数正确要分别检查。", fmt.Sprintf("calls = %d", calls))
	return nil
}
func (d *example) history(ctx context.Context) error {
	d.Input = "len 2 · cap 4"
	prior := make([]learn.Message, 2, 4)
	prior[0] = learn.Message{Role: "user", Text: "单价 7"}
	prior[1] = learn.Message{Role: "assistant", Text: "收到"}
	owner := prior[:4]
	owner[2].Text = "keep"
	d.add("history[:4]", "埋一个标记", "snapshotSessionEvent", "slices.Clone(history)", "原切片长 2、容量 4。持有同一底层数组的人在第 3 格写入标记。", owner[2].Text)
	failed := errors.New("example failure")
	out, err := learn.Chat(ctx, learn.ModelFunc(func(_ context.Context, in []learn.Message) (learn.Message, error) {
		d.add("Complete", "观察暂存消息", "deriveMessages", "model.Complete(ctx, pending)", "追加用户的新问题，模型已经能看见它。此刻旧切片的长度还没变。", fmt.Sprintf("模型 %d · 旧历史 %d", len(in), len(prior)))
		return learn.Message{}, failed
	}), prior, "单价呢")
	if !errors.Is(err, failed) {
		return errors.New("model should fail")
	}
	d.add("rollback", "故意返回错误", "assistant/message", "if err != nil {", "模型失败，不能交付这次问题或回答。只返回长度 2 够吗？还得看原数组的第 3 格。", fmt.Sprintf("len = %d", len(out)))
	d.add("owner[2]", "复查数组", "snapshotSessionEvent", "return append(pending", "keep 还在，说明临时追加没有改写旧数组。若直接 append 到 prior，这个格子会被占用。", fmt.Sprintf("len = %d · %s", len(out), owner[2].Text))
	return nil
}
func (d *example) trace(ctx context.Context) error {
	d.Input = "report 3 · 只读"
	r := &learn.Recorder{Inner: harness.Scripted{}}
	reg, err := harness.NewRegistry("status-only")
	if err != nil {
		return err
	}
	app := harness.App{Model: r, Registry: reg, Rounds: 2, Session: "demo"}
	res, err := app.Run(ctx, "report 3", "")
	if err != nil || len(r.Steps) != 2 {
		return errors.New("missing second request")
	}
	a, b := r.Steps[0], r.Steps[1]
	d.add("definitions", "看工具清单", "canonicalHeader", "range defs", "在调用边界复制允许展示的工具名。模型实际收到几个？", strings.Join(a.Tools, " · "))
	d.add("assistant", "核对请求", "assistant/message", "range out.ToolCalls", "脚本模型故意请求清单外的工具，看看执行层还能否拦住。", strings.Join(a.Requests, "\n"))
	d.add("Complete", "拦第二次请求", "secondMessages", "range in {", "数模型真正收到的消息。被拒绝的调用也要占据一个结果位置。", strings.Join(b.Roles, " → "))
	d.add("answer", "核对拒绝结果", "tool/result", "r.Steps = append", "这里有一个成功结果和一个拒绝。两项都回填后，模型才回答。", res.Text)
	return nil
}
func (d *example) edit() error {
	d.Input = "price.go · 局部编辑"
	w := harness.NewWorkbench()
	read := func() string {
		s, _ := w.Source("price.go")
		_, v, _ := strings.Cut(s, "{ ")
		v, _, _ = strings.Cut(v, " }")
		return v
	}
	d.add("Source", "定位旧行", "parseReadArgs", "func Patch(", "只有内存练习文件。先找出算错的表达式。", read())
	if err := learn.Patch(w, "price.go", "q", "n"); !errors.Is(err, harness.Code("ambiguous_match")) {
		return errors.New("ambiguous")
	}
	d.add("edit", "故意匹配两处", "applyLiteralEdit", "reg.Dispatch(call)", "只找 q 会匹配形参和返回表达式。没有请求全部替换，工具必须拒绝。", "ambiguous_match")
	d.add("Source", "确认失败未写入", "countOccurrences", "return code", "此时仍应当能读到旧文本。把匹配范围扩大到完整表达式再试。", read())
	if err := learn.Patch(w, "price.go", "return q + 7", "return q * 7"); err != nil {
		return err
	}
	d.add("edit", "精确替换一次", "formatEditOutput", "json.Marshal(", "现在只命中一处。读回文本能证明修改成功，函数行为还有待第 17 章的 Go 测试。", read())
	return nil
}
func (d *example) storage(ctx context.Context, q url.Values) error {
	budget, err := bounded(q, "budget", 6, 9)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "dsh-book-example-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	d.Detail = "在临时目录运行合成示例，读取证据后清理。步骤为教学观察点。"
	app, err := learn.Open(dir)
	if err != nil {
		return err
	}
	switch d.Sample {
	case "store":
		d.Input = "remember 7 → recall"
		if _, err = app.Run(ctx, "remember 7", ""); err != nil {
			return err
		}
		d.add("Run", "交给第一个实例", "static create", "return harness.App{", "让第一个 App 记下单价。它能正常退出，还需要证明记录真的可被新实例读取。", "remember 7")
		fresh, err := learn.Open(dir)
		if err != nil {
			return err
		}
		records, err := fresh.Replay("demo")
		if err != nil {
			return err
		}
		d.add("Replay", "新实例读盘", "persist", "Journal: harness.Journal", "用同一目录另建一个 App。两者不共享消息切片。这里只验证实例间交接。", fmt.Sprintf("revision × %d", len(records)))
		got, err := fresh.Run(ctx, "recall", "")
		if err != nil {
			return err
		}
		d.add("Run", "使用上一轮的事实", "deriveMessages", "Model: harness.Scripted", "第二个模型从恢复出的上下文取回单价。命令行的跨进程实验见正文。", got.Text)
	case "audit":
		d.Input = "3 次尝试"
		app.Audit = true
		if _, err = app.Run(ctx, "hello", ""); err != nil {
			return err
		}
		d.add("Commit", "建立成功对照", "turn/end", "case \"committed\"", "先提交一个正常回合。后面两次失败都不该让这段历史消失。", "hello")
		if _, err = app.Run(ctx, "loop", ""); !errors.Is(err, harness.Code("round_limit")) {
			return errors.New("limit expected")
		}
		d.add("round_limit", "耗完预算", "turn/end", "case \"failed\"", "脚本不断要求使用工具，轮次预算阻止它继续。这次没有成功版本。", "round_limit")
		stop := errors.New("stop")
		_, err = app.RunObserved(ctx, "hello", "", func(e harness.Event) error {
			if e.Type == "turn.completed" {
				return stop
			}
			return nil
		})
		if !errors.Is(err, stop) {
			return errors.New("stop expected")
		}
		d.add("turn.completed", "拦在提交之前", "invokeContainedSessionObservers", "switch a.Status", "课程让观察者在收到结束事件时返回错误。原版对观察者错误有独立隔离规则。", "观察者返回错误")
		proof, err := learn.Inspect(app, "demo")
		if err != nil {
			return err
		}
		d.add("Inspect", "按尝试日志复核", "this.paused", "app.Attempts(", "结算要以持久证据为准。第三次虽然产生了结束事件，仍未提交。", fmt.Sprintf("%d 已提交 · %d 失败", proof.Committed, proof.Failed))
	case "window":
		d.Input = fmt.Sprintf("预算 %d 条", budget)
		for _, prompt := range []string{"hello", "report 3", "bye"} {
			if _, err = app.Run(ctx, prompt, ""); err != nil {
				return err
			}
		}
		history, err := app.Replay("demo")
		if err != nil || len(history) != 3 {
			return errors.New("missing history")
		}
		d.add("Replay", "确定每轮成本", "selectCompactableRange", "cost := len", "按消息条数计。三轮里只有中间一轮带两个工具调用。", fmt.Sprintf("%d · %d · %d", len(history[0].Messages), len(history[1].Messages), len(history[2].Messages)))
		d.add("budget", "从最近一轮倒推", "toolPairingBalancedBefore", "cost > budget", "先给最后一轮留 2 条。再看能否一次容纳中间的 5 条，不能从工具结果中间切。", fmt.Sprintf("最多保留 %d 条", budget))
		view, err := learn.Window(history, budget)
		if err != nil {
			d.add("Window", "没有完整回合可留", "assertSelectedSpanStable", "latest turn does not fit", "连最新的完整一轮也放不下。交给上层明确报错。", err.Error())
			return nil
		}
		d.add("Window", "核对连续后缀", "toolPairingBalancedAfter", "range history[start:]", "显示选中条数与总条数。试着在 6 和 7 之间切换，观察为什么预算只差 1，结果却差 5。", fmt.Sprintf("%d / %d", len(view), len(history[0].Messages)+len(history[1].Messages)+len(history[2].Messages)))
	}
	return nil
}
