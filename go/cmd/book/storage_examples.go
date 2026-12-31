package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) storageExample(mode string) error {
	modes := map[string][]string{
		"storename":   {"normal", "digit", "path"},
		"storeowner":  {"first", "busy", "fail"},
		"storecommit": {"saved", "full", "retry"},
		"storestamp":  {"current", "compatible", "gap", "future"},
		"storeseed":   {"legacy", "empty", "slot", "bad"},
		"storebad":    {"ok", "cut", "type", "strict"},
		"storebatch":  {"mixed", "missing", "single"},
		"storeundo":   {"done", "undo", "unknown"},
		"storeclose":  {"closing", "retry", "failed", "empty"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown storage mode")
	}
	switch d.Sample {
	case "storename":
		d.storenameExample(mode)
	case "storeowner":
		d.storeownerExample(mode)
	case "storecommit":
		d.storecommitExample(mode)
	case "storestamp":
		d.storestampExample(mode)
	case "storeseed":
		d.storeseedExample(mode)
	case "storebad":
		d.storebadExample(mode)
	case "storebatch":
		d.storebatchExample(mode)
	case "storeundo":
		d.storeundoExample(mode)
	case "storeclose":
		d.storecloseExample(mode)
	}
	return nil
}

func (d *example) storenameExample(mode string) {
	name := map[string]string{"normal": "basket_2", "digit": "2_items", "path": "../other"}[mode]
	d.Input = "准备打开 " + name
	first := name[0] >= 'a' && name[0] <= 'z'
	ok := learn.DomainNameOK(name)
	result := "拒绝"
	if ok {
		result = "允许"
	}
	d.add("filename", "名称进入路径", "UNIT_NAME_RE", "func DomainNameOK", "把业务名放进文件名前要先约束它的写法。否则路径分隔符也可能变成名称的一部分。", name+".json")
	d.add("initial", "验证第一个字符", "defineDomain", "len(name) == 0", "先排除空串，再访问第一个字节。域名首字节只接受小写英文字母。", fmt.Sprintf("首字节合格 %t", first))
	d.add("shape", "把名字交给后端", "descriptorOf", "c == '_'", "后续字符还可包含数字或下划线。只有完整名称合法，才允许进一步决定布局和表集合。", result)
}

func (d *example) storeownerExample(mode string) {
	busy := mode == "busy"
	held := map[string]bool{"basket": busy}
	d.Input = fmt.Sprintf("打开 basket · 已占用 %t · 读取失败 %t", busy, mode == "fail")
	calls := 0
	ok := learn.ClaimDomain(held, "basket", func() error {
		calls++
		if mode == "fail" {
			return errors.New("格式错误")
		}
		return nil
	})
	state := "已打开"
	if !ok {
		if held["basket"] {
			state = "保持占用"
		} else {
			state = "归还名称"
		}
	}
	d.add("reserve", "在第一次读取前占名", "open", "if reserved[name]", "先看同一个名有没有正在使用的句柄。等待磁盘期间也必须把名字视为已被占用。", fmt.Sprintf("可申请 %t", !busy))
	d.add("load", "让唯一持有人加载", "register", "reserved[name] = true", "只有占名成功的申请才需要访问存储后端。已有持有者时调用计数应该保持为零。", fmt.Sprintf("发起读取 %d 次", calls))
	d.add("release", "辨别申请失败的原因", "reserved", "delete(reserved, name)", "读取失败要释放自己刚占的名字。重复申请失败时更要注意，原来的名字仍归别人所有。", fmt.Sprintf("%s · 调用 %d 次", state, calls))
}

func (d *example) storecommitExample(mode string) {
	next := 8
	if mode == "retry" {
		next = 9
	}
	d.Input = fmt.Sprintf("价格 7 → %d · 写满 %t", next, mode == "full")
	saved := 0
	n, notify := learn.CommitPrice(7, next, func(v int) error {
		if mode == "full" {
			return errors.New("空间不足")
		}
		saved = v
		return nil
	})
	signal := "静默"
	if notify {
		signal = "通知"
	}
	d.add("queue", "读已经提交的值", "enqueue", "func CommitPrice", "队列把前一项做完之后才允许本项读取基准价格，否则两次加价可能同时从七元起算。", "现价 7")
	d.add("save", "先尝试保存候选价", "update", "save(next)", "写盘回执是发布的前提。即使候选值已算出来，写入失败也必须能继续读到旧价格。", fmt.Sprintf("已保存新价 %t", saved != 0))
	d.add("change", "决定是否发送通知", "emitChanged", "return current, false", "通知发生在内存切换之后。观察者立刻重新读取时，看到的应当是刚提交的那个值。", fmt.Sprintf("价格 %d · %s", n, signal))
}

func (d *example) storestampExample(mode string) {
	old := []int{1, 3}
	stamp := map[string]int{"current": 4, "compatible": 1, "gap": 2, "future": 5}[mode]
	d.Input = fmt.Sprintf("当前 4 · 文件 %d · 兼容 %v", stamp, old)
	yes := learn.AcceptStamp(4, stamp, old)
	result := "拒绝"
	if yes {
		result = "接收"
	}
	d.add("read", "检查文件头", "parse", "current == stored", "同名文件也可能由另一个版本写出。先看是否恰好是当前版，避免旧数据被直接冒充为新数据。", fmt.Sprintf("同一版 %t", stamp == 4))
	d.add("list", "逐条检查允许的旧版本", "openSingleUnit", "stored == old", "声明允许第一版和第三版不意味着第二版也一定兼容。读取条件是集合成员关系。", fmt.Sprintf("旧版集合 %v", old))
	d.add("stamp", "决定能否继续", "writeAtomic", "return false", "接受文件允许把它读入内存。只有下一次写盘成功，文件中的版本才会变成当前版本。", result)
}

func (d *example) storeseedExample(mode string) {
	table, slot, compatible := mode == "empty", mode == "slot", mode != "bad"
	d.Input = fmt.Sprintf("表目录 %t · 全局槽 %t · 旧版兼容 %t", table, slot, compatible)
	seed := learn.SeedFromLegacy(table, slot, compatible)
	result := "保留分文件"
	if seed {
		result = "迁移旧行"
	} else if !compatible {
		result = "忽略旧档"
	}
	d.add("layout", "先找声明的表目录", "loadPerRecordState", "func SeedFromLegacy", "把已删空的表目录也视作存在。只检查记录数量会把用户刚删掉的数据重新找回来。", fmt.Sprintf("目录存在 %t", table))
	d.add("global", "再查全局槽", "hasNewState", "hasTable || hasGlobal", "当表目录缺失时，已写过的全局文件仍能说明分文件布局已经接手这个域。", fmt.Sprintf("已接管 %t", table || slot))
	d.add("seed", "决定旧整表能否参与", "bootstrapLegacyUnit", "return compatible", "只有首次拆分才需要确认旧整表的名称和版本。引导时迁移表内记录，全局槽取初始值。", result)
}

func (d *example) storebadExample(mode string) {
	outer, valid, allow := mode != "cut", mode == "ok", mode != "strict"
	d.Input = fmt.Sprintf("可识别 %t · 类型正确 %t · 允许隔离 %t", outer, valid, allow)
	result := learn.RecordFate(outer, valid, allow)
	d.add("record", "先认外层文件", "parseRecord", "if !envelope", "文件无法解析时还没有拿到业务值，记录不会进入业务校验，也不会触发自动备份。", fmt.Sprintf("进入业务校验 %t", outer))
	d.add("schema", "检验记录的业务类型", "backupRecord", "if valid", "外层可用后继续确认价格是否为整数。严格策略会阻止整次打开，宽松策略可逐行隔离。", fmt.Sprintf("业务类型错误 %t", outer && !valid))
	d.add("policy", "决定这条记录的去向", "backupStamp", "if allowBackup", "在支持单行备份的后端先移动原文件，再把它从当前视图中移开，其他商品仍然可读。", result)
}

func (d *example) storebatchExample(mode string) {
	have := map[string]bool{"A": true, "B": true}
	input := map[string][]string{"mixed": {"B", "X", "B", "A"}, "missing": {"X", "Y"}, "single": {"A", "A"}}[mode]
	d.Input = fmt.Sprintf("现有 A 和 B · 删除 %v", input)
	batch := learn.PresentOnce(have, input)
	result := strings.Join(batch, " · ")
	if len(batch) == 0 {
		result = "空批次"
	}
	d.add("set", "筛选真实存在的键", "deleteMany", "!present[key]", "删除请求可能来自一个已经过时的列表。进队列以后再核对哪些商品确实还存在。", fmt.Sprintf("原请求 %d 项", len(input)))
	d.add("save", "按第一次出现的顺序去重", "deleteRecords", "seen[key] = true", "重复出现的键只需要落盘一次。如果批次为空，连临时文件都不用创建。", fmt.Sprintf("实际删除 %d 项", len(batch)))
	d.add("emit", "全部移除之后逐项通知", "emitDeleted", "return batch", "提交整个批次后再逐项发事件。第一个回调看到的状态也必须已经移除后面的键。", result)
}

func (d *example) storeundoExample(mode string) {
	keys := []string{"A", "B"}
	var moved, undo []string
	d.Input = fmt.Sprintf("删除 A 和 B · 第二项失败 %t · 还原失败 %t", mode != "done", mode == "unknown")
	result := learn.StageDelete(keys, func(k string) bool {
		if k == "B" && mode != "done" {
			return false
		}
		moved = append(moved, k)
		return true
	}, func(k string) bool { undo = append(undo, k); return mode != "unknown" })
	d.add("stage", "把待删行改为暂存名", "deleteRecords", "for i, key := range keys", "先检查整批路径，再逐个移动。只有已经移动成功的项才应该出现在还原清单里。", fmt.Sprintf("已暂存 %v", moved))
	d.add("rollback", "受阻后逐项还原", "removeDocuments", "j := i - 1", "如果第二次移动失败，第一项仍应有机会恢复。只有移动成功的前缀需要撤销。", fmt.Sprintf("尝试还原 %v", undo))
	d.add("result", "确认当前状态是否可信", "restoreFailures", "!restore(keys[j])", "只要有一个还原动作失败，内存中原来的价格表就不能再当作可靠视图提供给读者。", result)
}

func (d *example) storecloseExample(mode string) {
	input := map[string][]string{"closing": {"ok", "close", "ok"}, "retry": {"fail", "ok", "close"}, "failed": {"unknown", "ok", "close"}, "empty": {"close", "ok"}}[mode]
	d.Input = fmt.Sprintf("入队顺序 %v", input)
	n := learn.DrainWrites(input)
	d.add("gate", "关闭先挡住新写入", "runClose", "input == \"close\"", "关闭信号之后出现的请求直接被拒绝。此前接收的操作仍需要按顺序给出结果。", fmt.Sprintf("关闭位置 %d", slices.Index(input, "close")+1))
	d.add("guard", "交给后端前检查可信状态", "enqueue", "closed || unknown", "普通失败允许处理下一项。状态未知时，即使后面的请求已经排队也不能再写入。", fmt.Sprintf("出现状态未知 %t", slices.Contains(input, "unknown")))
	d.add("finish", "释放旧句柄", "assertReadable", "return attempts", "统计确实到过后端的次数。只有排队任务都给出结果后，关闭才会结束并交还名称。", fmt.Sprintf("写盘 %d 次", n))
}
