package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

func (d *example) pluginsExample(mode string) error {
	modes := map[string][]string{
		"pluginmention":  {"emoji", "plain", "inside"},
		"pluginrefs":     {"two", "echo", "rename"},
		"pluginrecall":   {"large", "exact", "small"},
		"pluginaddress":  {"scoped", "bare", "empty"},
		"pluginorigin":   {"same", "path", "short"},
		"plugindep":      {"path", "alias", "version"},
		"registryurl":    {"bare", "full", "file"},
		"registryplan":   {"private", "mirror", "primary"},
		"installfault":   {"late", "missing", "mixed", "dns"},
		"registryblame":  {"echo", "origin", "hash"},
		"nextrelease":    {"all", "pre", "same"},
		"updateorigin":   {"plain", "alias", "protected"},
		"officialtarget": {"release", "source", "missing", "two"},
		"blockedbuild":   {"names", "wild", "plain"},
		"pendingbuild":   {"newone", "repeat", "known"},
		"builddecision":  {"stale", "fresh", "one"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown plugins mode")
	}
	switch d.Sample {
	case "pluginmention":
		d.pluginmentionExample(mode)
	case "pluginrefs":
		d.pluginrefsExample(mode)
	case "pluginrecall":
		d.pluginrecallExample(mode)
	case "pluginaddress":
		d.pluginaddressExample(mode)
	case "pluginorigin":
		d.pluginoriginExample(mode)
	case "plugindep":
		d.plugindepExample(mode)
	case "registryurl":
		d.registryurlExample(mode)
	case "registryplan":
		d.registryplanExample(mode)
	case "installfault":
		d.installfaultExample(mode)
	case "registryblame":
		d.registryblameExample(mode)
	case "nextrelease":
		d.nextreleaseExample(mode)
	case "updateorigin":
		d.updateoriginExample(mode)
	case "officialtarget":
		d.officialtargetExample(mode)
	case "blockedbuild":
		d.blockedbuildExample(mode)
	case "pendingbuild":
		d.pendingbuildExample(mode)
	case "builddecision":
		d.builddecisionExample(mode)
	}
	return nil
}

func (d *example) pluginmentionExample(mode string) {
	prefix, link := "🥝 ", "@[果](dsh-plugin:box)"
	if mode == "plain" {
		prefix = "货架"
	}
	if mode == "inside" {
		prefix = ""
		link = "@[🥝](dsh-plugin:box)"
	}
	d.Input = prefix + link
	a, b := learn.MentionSpan(prefix, link)
	d.add("text", "保留原始链接", "MENTION_SOURCE", "func MentionSpan", "收集完整标记的区间。前缀和链接内部都可能有表情，先把两段分开再观察各自占用多少字节。", fmt.Sprintf("前缀 %d 字节，标记 %d 字节", len(prefix), len(link)))
	d.add("position", "从显示位置计数", "formatPluginMention", "start := len", "浏览器把表情记为两个 UTF-16 单元，把空格和普通汉字各记为一个。标签转义也占位置。", fmt.Sprintf("起点 %d，标记宽度 %d", a, b-a))
	d.add("advance", "返回开区间终点", "nextPluginMention", "return start, start + width", "结束位置是下次匹配的起点。若把末字符的下标传回去，读者看到的选区会少一个括号。", fmt.Sprintf("[%d, %d)", a, b))
}

func (d *example) pluginrefsExample(mode string) {
	words := []learn.PluginWord{{Source: "plugin-reference", Name: "box", Label: "回填"}}
	if mode != "echo" {
		words = append(words, learn.PluginWord{Source: "user", Name: "box", Label: "苹果"})
	}
	if mode == "two" {
		words = append(words, learn.PluginWord{Source: "user", Name: "stock", Label: "库存"})
	}
	if mode != "echo" {
		words = append(words, learn.PluginWord{Source: "user", Name: "box", Label: "梨"})
	}
	d.Input = fmt.Sprintf("共 %d 个标记，第一条来自回填", len(words))
	names := []string{}
	for _, w := range learn.FirstMentions(words) {
		names = append(names, w.Label)
	}
	out := strings.Join(names, "、")
	if out == "" {
		out = "忽略"
	}
	d.add("all", "先让解析器保留重复", "parsePluginMentions", "type PluginWord struct", "链接语法只决定能否识别，不知道说话者是谁。每个结果还应当和原来的消息来源放在一起。", d.Input)
	d.add("role", "把回填资料排除", "uniqueReferences", "w.Source != \"user\"", "如果先登记再过滤，自动写入的第一个名称会使真正的用户请求消失。把来源判断放在登记前。", fmt.Sprintf("用户标记 %d 个", len(words)-1))
	d.add("first", "按包名保留第一次", "seen", "seen[w.Name] = true", "同一个包可以有不同展示名。字典只判断见过没有，结果顺序来自输入切片。", out)
}

func (d *example) pluginrecallExample(mode string) {
	p, r := 11, 15
	if mode == "small" {
		p, r = 2, 3
	} else if mode == "exact" {
		p, r = 8, 12
	}
	d.Input = fmt.Sprintf("%d 个包，一个包有 %d 行", p, r)
	n, k, omitted := learn.RecallBudget(p, r)
	d.add("choose", "先限制要查的包", "expandPluginReferenceMessages", "count := min", "先限包数再访问目录。即使用户提到了很多包，查询也只处理有机会显示的那一部分。", fmt.Sprintf("查前 %d 个包", n))
	d.add("rows", "单个包再限制行数", "MAX_ROWS", "visible := min", "行数上限作用于每个包，不能拿全部包的总行数去扣。保留当前包真正的条目总数。", fmt.Sprintf("本包显示 %d 行，实际 %d 行", k, r))
	d.add("context", "让模型知道还有省略", "renderPluginReferenceContext", "omitted := packages - count", "最终摘要只带需要的字段，同时区分没有更多资料和还有资料没有展示两种情况。", fmt.Sprintf("%d 包，显示 %d 行，另省 %d 包", n, k, omitted))
}

func (d *example) pluginaddressExample(mode string) {
	s := "@shop/stock@^2"
	if mode == "bare" {
		s = "@shop/stock"
	} else if mode == "empty" {
		s = "@shop/stock@"
	}
	d.Input = s
	name, v, ok := learn.PackageRequest(s)
	out := name + " 选 " + v
	if !ok {
		out = "拒绝"
	} else if v == "" {
		out = name + " 用默认版本"
	}
	d.add("kind", "先确认输入类别", "ParsedInstallSpec", "value := strings.TrimSpace", "此处给定的是注册表声明。真正的入口还会先识别本地目录、远端压缩包和仓库地址。", d.Input)
	d.add("scope", "首字符留给作用域", "parseInstallSpec", "strings.IndexByte", "从第二个字节开始找分隔符，开头的作用域符号仍是包名的一部分。找不到时保留完整名称。", "包名 "+name)
	d.add("version", "区分缺省和给了空值", "PACKAGE_NAME", "return name, version", "没有写分隔符可以选择默认版本。写了分隔符就要跟一个范围，避免把输入错误变成意外安装。", out)
}

func (d *example) pluginoriginExample(mode string) {
	v := strings.Repeat("b", 40)
	sub := "fruit"
	if mode == "path" {
		sub = "gift"
	} else if mode == "short" {
		v = v[:8]
	}
	d.Input = fmt.Sprintf("新提交 %d 位，子目录 %s", len(v), sub)
	old := learn.PinnedSource("market/stock.git", strings.Repeat("a", 40), "/fruit/")
	next := learn.PinnedSource("market/stock", v, sub)
	out := "来源不同"
	if next == "" {
		out = "不能固定"
	} else if next == old {
		out = "来源相同"
	}
	d.add("fixed", "先验证提交长度", "FULL_COMMIT", "len(revision) != 40", "先证明这个声明指向稳定的版本。短编号和分支可能改变含义，不能用作可还原的旧声明。", d.Input)
	d.add("digits", "验证每一位", "pinnedGitOrigin", "hex.DecodeString", "光看长度仍会放过任意四十个字母。十六进制校验通过后才可以比较仓库和子目录。", fmt.Sprintf("新声明可比较 %t", next != ""))
	d.add("same", "对照来源键", "location", "strings.TrimSuffix", "去掉仓库的惯用后缀与子目录两侧的斜杠。两个不同版本可以同源，两个同库的子目录会得出不同键。", out)
}

func (d *example) plugindepExample(mode string) {
	name, v := "box", "link:../fruit"
	if mode == "alias" {
		name = "shop"
	} else if mode == "version" {
		v = "^1"
	}
	d.Input = name + " 保存为 " + v
	s := learn.SavedDependency(filepath.Join("demo", "profile"), name, "box", v)
	out := s
	if i := strings.Index(s, "link:"); i >= 0 {
		out = "链接 " + filepath.Base(s[i+5:])
		if i > 0 {
			out = name + " " + out
		}
	}
	d.add("split", "区分版本和位置", "NON_REGISTRY_VALUE", "strings.Cut(value", "先读清单字段的前缀。纯版本与本地目录需要不同的还原规则，不能对两者都做路径解析。", d.Input)
	d.add("base", "使用清单所在位置", "dependencySpec", "filepath.Join(dir, location)", "本地相对依赖以配置目录为基准。示例用虚拟目录生成路径，运行命令的位置不会改变它。", s)
	d.add("alias", "保留原来的安装名", "packageName", "if name != actual", "用户通过清单里保存的键访问插件。即使本地目录和包相同，丢掉别名也会让原先的配置找不到它。", out)
}

func (d *example) registryurlExample(mode string) {
	s := "https://BOX.example.org/store"
	if mode == "full" {
		s = "https://box.example.org/store/"
	} else if mode == "file" {
		s = "file:///store"
	}
	d.Input = s
	result := learn.RegistryBase(s)
	out := result
	if out == "" {
		out = "拒绝"
	}
	d.add("parse", "解析整段地址", "normalizeRegistry", "url.Parse(raw)", "用网址解析器把协议、主机和路径分开，避免直接切割斜杠时意外丢掉子目录。", d.Input)
	d.add("allow", "收窄入口", "protocol", "u.Scheme !=", "文件路径与远端软件源属于两种输入。此处只接受明确的网络协议和无额外身份信息的主机。", fmt.Sprintf("允许作为软件源 %t", result != ""))
	d.add("base", "把路径当作目录", "pathname", "strings.HasSuffix(u.Path", "路径以斜杠结束，之后解析相对包名时才能保留原有的目录层级。已经规范的输入保持原样。", out)
}

func (d *example) registryplanExample(mode string) {
	first := "private"
	known := []string{"main", "mirror", "backup", "mirror"}
	if mode == "mirror" {
		first = "mirror"
	} else if mode == "primary" {
		first = "main"
	}
	d.Input = "首选 " + first + "，候选 " + strings.Join(known, "、")
	chain := learn.RegistryFallback(first, known)
	d.add("initial", "先放请求的首选项", "registryPlan", "out := []string{first}", "这里传入已规范的简称。首选由调用方提供，不受后面配置列表的次序影响。", d.Input)
	d.add("known", "核实首选的归属", "keys", "!slices.Contains(known, first)", "无法证明私有源允许回退时只尝试该入口。否则仅仅查询包名就可能令另一台服务器知道它。", fmt.Sprintf("允许候补 %t", slices.Contains(known, first)))
	d.add("plan", "保留可用顺序", "normalizedFirst", "!slices.Contains(out, next)", "其余候选按配置次序补入，已经出现的来源不再加入，包括列表中再次出现的首选镜像。", strings.Join(chain, " → "))
}

func (d *example) installfaultExample(mode string) {
	log := "ENOTFOUND E404"
	if mode == "dns" {
		log = "ENOTFOUND"
	}
	late, missing := mode == "late", mode == "late" || mode == "missing"
	d.Input = fmt.Sprintf("诊断 %s，超时 %t，缺程序 %t", log, late, missing)
	out := learn.PackageFault(late, missing, log)
	d.add("facts", "分开保存两类证据", "InstallFailureFacts", "func PackageFault", "程序是否启动、是否超时由运行器报告，文字只是独立的一类证据。保留各字段才可以说明结论由何而来。", d.Input)
	d.add("process", "先判断执行情况", "classifyInstallFailure", "if timeout", "运行器已经确定的结束原因优先。构造两种信号同时出现的输入，检查处理次序能否稳定复现。", fmt.Sprintf("需要读诊断 %t", !late && !missing))
	d.add("order", "按规则顺序归类", "LOG_KINDS", "strings.Contains(log, \"E404\")", "两个诊断都出现时，以固定规则表决定主要原因。后面排在什么位置不改变归类。", out)
}

func (d *example) registryblameExample(mode string) {
	kind := "network"
	log := "request git.example.org\nerror mirror.example.org"
	if mode == "origin" {
		log = "error git.example.org"
	} else if mode == "hash" {
		kind = "integrity"
	}
	d.Input = kind + "，" + strings.ReplaceAll(log, "\n", " / ")
	ok := learn.MirrorRetry(kind, "git.example.org", log)
	out := "停止"
	if ok {
		out = "可换源"
	}
	d.add("kind", "排除不可重试项", "NEXT_REGISTRY_KINDS", "if kind !=", "换软件源只能改变软件源这一段请求。完整性检查已经失败时，换一个网址并没有解释原来的问题。", d.Input)
	d.add("line", "逐行找失败的主机", "attributeFailure", "strings.Contains(line, \"error\")", "主机名可能仅出现在普通回显里。把诊断标志和主机名限定在同一行，才能缩小归因范围。", fmt.Sprintf("共有 %d 行", strings.Count(log, "\n")+1))
	d.add("next", "决定是否还有候补", "attempts", "return true", "此处只决定是否可以尝试候补项。执行器还须检查剩余地址和取消信号，避免已经停止的操作继续联网。", out)
}

func (d *example) nextreleaseExample(mode string) {
	versions := []string{"old", "v1.1.0-rc.2", "v1.1.0-rc.11", "v1.1.0", "v1.0.0+work"}
	base := "v1.0.0"
	if mode == "pre" {
		base = "v1.1.0-rc.2"
	} else if mode == "same" {
		base = "v1.1.0"
	}
	d.Input = "已装 " + base + "，返回 " + strings.Join(versions, "、")
	valid := learn.SortCandidates(base, versions)
	out := strings.Join(valid, "、")
	if out == "" {
		out = "没有更新"
	}
	d.add("shape", "版本表单独保存", "newerVersions", "var out []string", "把软件源的原始列表保留下来，过滤和排序都写入新切片。这样方便回头诊断损坏的响应。", d.Input)
	d.add("valid", "比较有效版本", "rcompare", "semver.Compare(v, current)", "先排除损坏的数据和优先级相同的版本。构建后缀可以不同，但这不表示有必要升级。", fmt.Sprintf("严格更新的有 %d 项", len(valid)))
	d.add("ordered", "按语义优先级排序", "prerelease", "slices.SortStableFunc", "预发布标签末尾是数字时按数字大小比较。在相同的主次补丁版本下，正式版又排在所有预发布版前面。", out)
}

func (d *example) updateoriginExample(mode string) {
	source := "stock@1.0.0"
	protected := mode == "protected"
	if mode == "alias" {
		source = "stock@npm:other"
	}
	d.Input = fmt.Sprintf("来源 %s，受保护 %t", source, protected)
	allowed := learn.Replaceable(true, protected, "stock", source)
	out := "停止"
	if allowed {
		out = "可继续核对"
	}
	d.add("owner", "先核实管理权", "updateRefusal", "if !installed || protected", "存在一个更新版本不会给调用者新增权限。当前配置没有直接管理的组件和受保护的管理器都应停下。", d.Input)
	d.add("installed", "取出原来的范围", "installed", "strings.CutPrefix", "把旧安装名称与版本范围拆开。这个小实验只处理同名的注册表路径，进阶实现另有固定提交的分支。", fmt.Sprintf("符合安装名 %t", strings.HasPrefix(source, "stock@")))
	d.add("alias", "剔除重定向声明", "parsedForRegistry", "!strings.Contains(version", "别名让安装名与真正的软件包不再一致。只靠安装名查出的版本无法证明还可以还原旧依赖。", out)
}

func (d *example) officialtargetExample(mode string) {
	workspace := mode != "release"
	matches := 1
	patches := mode != "missing"
	if mode == "two" {
		matches = 2
	} else if !workspace {
		matches = 0
	}
	d.Input = fmt.Sprintf("工作区 %t，同名包 %d，补丁齐全 %t", workspace, matches, patches)
	out := learn.BundleLocation(workspace, matches, true, patches)
	d.add("environment", "先认清安装方式", "officialBundleInstallTarget", "if !workspace", "发行版已经指定官方包版本。只有从源码运行并具有工作区依赖的宿主才需要检查本地源码树。", d.Input)
	d.add("select", "检查唯一候选", "matches", "matches != 1", "重名和缺失都会使选择缺乏根据。不能取列表里碰巧出现的第一项，也不能在这里猜测其他版本。", fmt.Sprintf("有唯一候选 %t", matches == 1))
	d.add("ready", "最后判断能否链接", "bundlePatchPaths", "return \"工作区链接\"", "即使包名、版本与主入口都相符，补丁缺失仍会让装配失败。等证据齐全后再返回本地链接。", out)
}

func (d *example) blockedbuildExample(mode string) {
	line := "Ignored build scripts: stock, *, fruit?, @shop/box"
	if mode == "wild" {
		line = "Ignored build scripts: *, fruit?"
	} else if mode == "plain" {
		line = "installing stock"
	}
	d.Input = line
	names := learn.BuildNames(line)
	out := strings.Join(names, "、")
	if out == "" {
		out = "没有申请"
	}
	d.add("marker", "只认明确的诊断", "IGNORED_BUILDS", "strings.Cut(line", "普通输出也可能提到包名。这里有固定的诊断标记，只有标记后面的数据才会进入候选。", d.Input)
	d.add("keys", "按项检查", "carriesCredential", "name := strings.TrimSpace", "先把名称周围的空格清掉，实际宿主还需要检查键里有没有不适合保存的网络身份信息。", fmt.Sprintf("有效项共 %d 个", len(names)))
	d.add("scope", "限定实际批准范围", "blockedBuildNames", "strings.ContainsAny(name", "通配模式会影响以后还没见过的包。让人只决定当前受阻的具体构建项，其他项继续保留原状。", out)
}

func (d *example) pendingbuildExample(mode string) {
	current := map[string]string{"stock": "同意", "box": "拒绝"}
	names := []string{"stock", "box"}
	if mode != "known" {
		names = append(names, "fruit")
	}
	if mode == "repeat" {
		names = append(names, "fruit")
	}
	d.Input = "原有 stock 同意，box 拒绝。收到 " + strings.Join(names, "、")
	next := learn.MergeBuildQueue(current, names)
	key := "fruit"
	if mode == "known" {
		key = "box"
	}
	out := fmt.Sprintf("%d 项，%s %s", len(next), key, next[key])
	d.add("read", "先读取收据上的决定", "readPolicy", "maps.Copy(out, current)", "在临时结果里复制已有决定。真实宿主先检查策略文档结构，再为本次操作构造可修改的视图。", d.Input)
	d.add("known", "已拒绝也算见过", "pending", "known := out[name]", "单独看同意清单会丢失拒绝记录。用键是否存在来判断是否见过，三种状态都应当被识别。", "box 仍为"+next["box"])
	d.add("add", "只给新键标待定", "recordPendingBuilds", "out[name] = \"待定\"", "同一个新键在一轮中出现两次，第一次写入后第二次就会命中已有记录，不再生成额外决定。", out)
}

func (d *example) builddecisionExample(mode string) {
	state := map[string]string{"apple": "待定", "box": "待定"}
	names := []string{"apple", "box"}
	if mode == "stale" {
		state["box"] = "拒绝"
	} else if mode == "one" {
		names = names[:1]
	}
	d.Input = "最新 box 决定为" + state["box"] + "，本次提交 " + strings.Join(names, "、")
	next, ok := learn.ApprovePending(state, names)
	out := "原样保留"
	if ok && next["apple"] == "同意" {
		out = "只同意 apple"
		if next["box"] == "同意" {
			out = "两项同意"
		}
	}
	d.add("request", "核实这次申请", "approvedBuilds", "for _, name := range names", "确认界面上选中的申请和当前策略中的决定分开保存。前者表示用户想做什么，后者可能已经有了变化。", d.Input)
	d.add("validate", "先完整检查一遍", "approveBuilds", "current[name] != \"待定\"", "不要在检查第一项时立刻把它改成同意。第二项如果过期，整个请求都应该保持提交前的状态。", fmt.Sprintf("整批仍然有效 %t", ok))
	d.add("publish", "一次发布新决定", "writeFileAtomic", "out[name] = \"同意\"", "检查全部通过才克隆并设置选中的键。调用方拿到成功结果后才能用它替换旧策略。", out)
}
