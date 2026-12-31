package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"dsh-lesson/learn"
)

var pluginCommandScenarios = map[string]launchScenario{
	"plugintail": {[]string{"why", "again", "late"}, [3]launchStep{
		{"识别插件入口", "requiredOption", "flag, value, joined", "先看子命令恢复自己的帮助选项，再观察缺少配置选择器时为什么不能启动包管理器。"},
		{"防止重复选择", "selectProfile", "if name != \"\"", "重复写相同名称也要拒绝，核对第一次选择是何时交给后续参数解析器的。"},
		{"转交余下的词", "runPlugin", "return name, words", "沿着分发处检查传入的是原始参数数组，最终退出码仍来自实际管理命令。"},
	}},
	"versionargs": {[]string{"grant", "twice", "revoke", "missing"}, [3]launchStep{
		{"先认出保留命令", "versionCommand", "if action != \"allow-version\"", "把命令由授权改成 why，观察哪一层认出它不属于内部命令并结束解析。"},
		{"每个位置只能赋值一次", "argumentsIterator", "case word == \"--accept-risk\"", "分别追踪风险开关与运行时版本的赋值条件，重复项不会以最后一次输入覆盖前一次。"},
		{"检查授权请求是否齐全", "packageVersion", "return v, v.Package", "拆开作用域包名与运行时版本的来源，缺少哪一项会阻止请求送往规则写入层。"},
	}},
	"manageinit": {[]string{"custom", "shipped", "broken"}, [3]launchStep{
		{"先取锁再检查清单", "runPluginCommand", "if exists", "沿创建目录、获得清单锁、再次确认文件是否存在这三步，推导两个管理进程谁负责首次初始化。"},
		{"选择初始插件列表", "PROFILE_TEMPLATES", "selected, known", "同一个初始化入口分别传入内置与自定义名称，比较模板和默认插件列表在哪一步分开。"},
		{"只补充缺失的文件", "initProfile", "return slices.Clone", "找到生成包清单、用户补丁和工作区设置的三个分支，核对哪些已有内容会保持原样。"},
	}},
	"versionreply": {[]string{"allow", "old", "revoke", "broken"}, [3]launchStep{
		{"确认精确版本对", "validatePluginVersionExemption", "if !exact", "从最后一个分隔符拆出包版本，核对带作用域的名称和范围表达式为何会得到不同结果。"},
		{"判断谁可以写规则", "setProfileVersionExemption", "if allow && (!v.Risk", "检查风险确认和运行时一致性只在哪个方向生效，想一想升级后怎样清理旧规则。"},
		{"只确认已提交的修改", "writeFileAtomic", "if err := save(allow)", "沿锁内重读、检查可写性、追加或移除、原子写入追踪，找出允许向用户报成功的最早位置。"},
	}},
	"localarg": {[]string{"file", "link", "flag"}, [3]launchStep{
		{"记住调用者的位置", "process.cwd", "prefix, body :=", "分开记录启动命令时的目录和选中的配置目录，下一步会同时用到这两个路径。"},
		{"判断是否为显式相对路径", "anchorPathSpec", "if first != \".\"", "查看 file 与 link 两个前缀怎样被保留，再举一个以点开头却不应改写的包参数。"},
		{"整词交给子进程", "execa", "return prefix + filepath.Join", "核对每一个参数在进入新工作目录之前怎样转换，带空格的相对地址仍然只占数组的一项。"},
	}},
	"installspecs": {[]string{"add", "why", "empty", "filter"}, [3]launchStep{
		{"认出操作词", "INSTALL_COMMANDS", "for _, arg := range argv", "观察查找第一个非选项参数的逻辑，说明为什么出现在 why 后面的 add 不能变成安装动词。"},
		{"取出显式目标", "namedSpecs", "switch names[0]", "对比带包名与不带包名的安装命令，逐个标记哪些位置只参与转交而不参与版本预查。"},
		{"把选项和目标分开", "registryFlags", "return names[1:]", "查看仓库选项为什么仍要传给查询命令，同时验证它不占用待检查包名的位置。"},
	}},
	"precheck": {[]string{"deny", "unknown", "exempt"}, [3]launchStep{
		{"取得安装前的证据", "namedSpecManifest", "info := lookup(name)", "本地目录可读清单，仓库目标需要查询，压缩包可能必须等安装以后才有可校验的内容。"},
		{"区分冲突和例外", "evaluatePluginCompatibility", "if info.Known &&", "先找到无法满足的运行时要求，再带着包名、实际版本和当前版本检查精确授权。"},
		{"决定是否启动安装", "preflight", "return name, true", "沿预查异常和已知冲突两条出口分别往下走，确认只有哪一种情况在启动安装前返回。"},
	}},
	"livetail": {[]string{"short", "long", "quiet"}, [3]launchStep{
		{"计算允许保留的旧字节", "append", "remain := max", "查看合并缓冲区如何以字节为单位截取末尾，考虑单个分片已经大于预算时旧内容能留下多少。"},
		{"区分终端和后台调用", "stdout", "if live == nil", "原版命令行直接继承输出流，服务路径自行读管道。找出何时可以将完整输出交给终端。"},
		{"交出当前分片", "collect", "live.Write(chunk)", "跟随活动计时、日志写入、输出回调和尾部更新的先后关系，确认转发时用的是哪一块字节。"},
	}},
	"hostlookup": {[]string{"plain", "absent", "bundle"}, [3]launchStep{
		{"先按安装位置找", "resolveBundleDir", "for _, root := range roots", "交换安装目录和配置目录的查询顺序，推导同一个包名会不会得到另一份插件定义。"},
		{"以清单存在为命中条件", "packageDirFromAnchor", "found, bundle := lookup", "分清只剩空目录和存在普通包清单的两种状态，确定哪个状态还会继续寻找同名包。"},
		{"命中后再读插件声明", "bundleManifest", "return root, bundle", "看普通依赖的清单被怎样识别，找出为何没有补丁声明也不会重新回到目录查找循环。"},
	}},
	"layerselect": {[]string{"add", "order", "remove"}, [3]launchStep{
		{"从原来的启用顺序出发", "previous", "for _, name := range selected", "把不在前后依赖集合中的内置项单列出来，再追踪旧依赖被移除或失去插件声明时的分支。"},
		{"只考虑本次新增的依赖", "beforeDeps", "if slices.Contains(before, name)", "旧依赖以前可能被用户主动停用，找到让这次安装不去改变旧选择的判断条件。"},
		{"按清单次序追加", "bundles.includes", "if bundle(name)", "把依赖顺序和启用顺序写成两列，核对本次新增但已经选中的插件为何只会出现一次。"},
	}},
	"activateall": {[]string{"ok", "unsupported", "same", "disk"}, [3]launchStep{
		{"逐个检查支持平台", "assertBundlePlatform", "if e := check(name)", "为名称非法、格式无效和合法却不支持当前机器这三类输入分别跟一次错误出口。"},
		{"有拒绝时保持原列表", "unsupported", "if slices.Equal(current, next)", "观察依赖检查结束后在哪一行统一拒绝，判断先成功加入候选的插件有没有机会写进清单。"},
		{"确认整份列表一次落盘", "saveManifest", "if e := save(slices.Clone", "查看原子写入只替换哪个文件，说明为什么依赖的安装成功并不能保证插件已写进启用列表。"},
	}},
	"installend": {[]string{"repair", "badrepair", "platform", "child", "ok"}, [3]launchStep{
		{"先看子进程是否成功", "exitCode", "if exit != 0", "判断能否进入安装后的核对分支，在失败、超时和正常返回之间追踪谁有资格改变选择。"},
		{"还原后检查重装结果", "hadLockfile", "if repair() != nil", "先还原旧文件再按先前有没有锁文件选择重装方式，最后检查修复进程是否也成功退出。"},
		{"决定是否启用和怎样退出", "reconcile", "if activate() != nil", "区分包内容不可信与平台无法启用，两类失败可能共用退出码，留下的磁盘状态却不同。"},
	}},
}

// The reader calls the same functions as the exercises. Process and file I/O
// are replaced by local callbacks so that changing a mode never installs a package.
func pluginCommandObservations(sample, mode string) (input, middle, result string) {
	switch sample {
	case "plugintail":
		words := []string{"--profile", "shop", "why", "stock", "--help"}
		if mode == "again" {
			words = []string{"--profile=shop", "--profile=audit", "add", "stock"}
		}
		if mode == "late" {
			words = []string{"--profile=shop", "add", "stock", "--profile", "audit"}
		}
		input = "plugin " + strings.Join(words, " ")
		profile, tail, ok := learn.PluginTail(words)
		middle = fmt.Sprintf("找到合法选择器和转交点 %t", ok)
		result = "拒绝转交"
		if ok {
			result = fmt.Sprintf("%s 收到 %v", profile, tail)
		}
	case "versionargs":
		action := "allow-version"
		if mode == "revoke" {
			action = "revoke-version"
		}
		words := []string{"@shop/quote@1.0.0", "--dsh-version=2.0.0"}
		if mode != "missing" {
			words = append(words, "--accept-risk")
		}
		if mode == "twice" {
			words = append(words, "--accept-risk")
		}
		input = action + " " + strings.Join(words, " ")
		v, ok := learn.ReadVersionArgs(action, words)
		middle = fmt.Sprintf("语法完整 %t · 运行时 %q", ok, v.Runtime)
		result = "拒绝语法"
		if ok {
			result = fmt.Sprintf("请求 %s · 同意 %t", v.Package, v.Risk)
		}
	case "manageinit":
		name := "shop"
		if mode == "shipped" {
			name = "headless"
		}
		existing := mode == "broken"
		input = fmt.Sprintf("管理 %s · 清单存在 %t", name, existing)
		selected, write := learn.ManagementPlan(name, existing, map[string][]string{"headless": {"base", "headless"}})
		middle = fmt.Sprintf("初始化 %t · 不读用户补丁", write)
		result = "保留旧清单"
		if write {
			result = fmt.Sprint("初始化 ", selected)
		}
	case "versionreply":
		v := learn.VersionArgs{Package: "stock@1.0.0", Runtime: "2.0.0", Risk: true}
		action := "allow-version"
		if mode == "old" || mode == "revoke" {
			v.Runtime = "1.0.0"
		}
		if mode == "revoke" {
			action = "revoke-version"
			v.Risk = false
		}
		calls := 0
		reply, ok := learn.ApprovalAction(action, v, "2.0.0", true, func(bool) error {
			calls++
			if mode == "broken" {
				return errors.New("invalid policy")
			}
			return nil
		})
		input = fmt.Sprintf("%s · 目标 %s · 当前 2.0.0", action, v.Runtime)
		middle = fmt.Sprintf("同意风险 %t · 规则文件可写 %t", v.Risk, mode != "broken")
		result = "没有成功回执"
		if ok {
			result = "回执 " + reply
		}
		result += fmt.Sprintf(" · 写入尝试 %d", calls)
	case "localarg":
		arg := map[string]string{"file": "file:../quote 1.tgz", "link": "link:./stock", "flag": "--output=./bill"}[mode]
		input = fmt.Sprintf("调用目录 /shop/work · 参数 %q", arg)
		middle = "子进程工作目录为配置目录"
		result = "交给 pnpm 的一个参数 " + filepath.ToSlash(learn.AnchorLocal(arg, "/shop/work"))
	case "installspecs":
		input = map[string]string{"add": "--silent add stock --save-dev tea stock", "why": "why add stock", "empty": "install --offline", "filter": "--filter shop add tea"}[mode]
		words := strings.Fields(input)
		specs := learn.InstallWords(words)
		middle = fmt.Sprintf("仍转交 %d 个参数", len(words))
		result = fmt.Sprint("预查 ", specs)
	case "precheck":
		info := learn.PreflightResult{Known: mode != "unknown", Conflict: mode != "unknown", Exempt: mode == "exempt"}
		input = fmt.Sprintf("add stock · 查到清单 %t", info.Known)
		name, stop := learn.FirstDenial([]string{"stock"}, func(string) learn.PreflightResult { return info })
		middle = fmt.Sprintf("已知冲突 %t · 精确授权 %t", info.Conflict, info.Exempt)
		result = "安装后再核对"
		if stop {
			result = "安装前拒绝 " + name
		}
	case "livetail":
		chunk := "DE"
		if mode == "long" {
			chunk = "响响DONE"
		}
		var screen bytes.Buffer
		var live io.Writer = &screen
		if mode == "quiet" {
			live = nil
		}
		tail, _ := learn.ObserveProcess([]byte("ABC"), []byte(chunk), 4, live)
		input = "原尾部 ABC · 新分片 " + chunk
		middle = fmt.Sprintf("上限 4 字节 · 新片 %d 字节", len(chunk))
		printed := screen.String()
		if printed == "" {
			printed = "空"
		}
		result = fmt.Sprintf("终端 %s · 尾部 %s", printed, tail)
	case "hostlookup":
		manifests := map[string]bool{"shop": true}
		if mode != "absent" {
			manifests["host"] = mode == "bundle"
		}
		var seen []string
		root, ready := learn.HostSources([]string{"host", "shop"}, func(s string) (bool, bool) {
			seen = append(seen, s)
			b, ok := manifests[s]
			return ok, b
		})
		input = "本地 fresh 有补丁 · 安装层" + map[string]string{"plain": "是普通包", "absent": "无清单", "bundle": "有补丁"}[mode]
		middle = fmt.Sprint("查过 ", seen)
		result = fmt.Sprintf("命中 %s · 插件 %t", root, ready)
	case "layerselect":
		before := []string{"disabled", "gone", "tax"}
		selected := []string{"base", "gone", "tax"}
		after := []string{"disabled", "tax"}
		if mode == "add" {
			after = append(after, "stock", "paper", "alarm")
		}
		if mode == "order" {
			after = append(after, "alarm", "paper", "stock")
		}
		next := learn.PlanBundles(before, after, selected, func(s string) bool { return s != "paper" })
		input = fmt.Sprintf("旧依赖 %v · 旧选择 %v", before, selected)
		middle = fmt.Sprint("新依赖 ", after)
		result = fmt.Sprint("启用 ", next)
	case "activateall":
		current := []string{"base"}
		next := []string{"base", "stock", "receipt"}
		if mode == "same" {
			current = slices.Clone(next)
		}
		writes := 0
		var checked []string
		changed, err := learn.CommitSelection(current, next, next[1:], func(s string) error {
			checked = append(checked, s)
			if mode == "unsupported" && s == "receipt" {
				return errors.New("平台不支持")
			}
			return nil
		}, func([]string) error {
			writes++
			if mode == "disk" {
				return errors.New("只读文件")
			}
			return nil
		})
		input = fmt.Sprintf("现有 %v · 候选 %v", current, next)
		middle = fmt.Sprint("检查 ", checked)
		if err != nil {
			middle += " · " + err.Error()
		}
		result = fmt.Sprintf("已更新 %t · 写入尝试 %d", changed, writes)
	case "installend":
		child := 0
		if mode == "child" {
			child = 23
		}
		var calls []string
		stage := func(step string, fail bool) func() error {
			return func() error {
				calls = append(calls, step)
				if fail {
					return errors.New("refused")
				}
				return nil
			}
		}
		code, state := learn.FinishPluginRun(child, stage("核对", mode == "repair" || mode == "badrepair"), stage("恢复", mode == "badrepair"), stage("启用", mode == "platform"))
		input = fmt.Sprintf("包管理器退出 %d · %s", child, map[string]string{"repair": "版本不符", "badrepair": "版本不符且重装失败", "platform": "平台不支持", "child": "子进程已停止", "ok": "校验通过"}[mode])
		middle = fmt.Sprint("执行 ", calls)
		result = fmt.Sprintf("退出 %d · %s", code, map[string]string{"restored": "已恢复旧依赖", "repair-failed": "修复未完成", "child": "子进程退出", "installed-only": "只保留依赖", "accepted": "安装通过"}[state])
	}
	return
}
