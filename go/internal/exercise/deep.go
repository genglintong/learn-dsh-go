package exercise

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Deep exercises replace a single real runtime file at build time. They use
// the original Go package, including its private types and helpers.
var Deep = map[int]Chapter{
	4: {"runtime", "validCalls", "执行第一个工具之前先检查整批调用", `
 for _,c:=range calls{
  if c.ID==""{return false}
 }
 return true`},
	7: {"deepseek", "readAssistant", "从真实 provider 的响应流收齐文本和调用，损坏时不交付", `
 scanner:=bufio.NewScanner(body)
 for scanner.Scan(){
  if scanner.Text()=="data: [DONE]"{return Message{Role:"assistant"},nil}
 }
 return Message{},Code("provider_stream")`},
	9: {"store", "Commit", "先写完整记录，再原子发布到唯一的 revision", `
 if !sessionID.MatchString(session){return Code("invalid_session")}
 if record.Revision<1||record.Revision>99999999||!record.valid(record.Revision){
  return Code("session_corrupt")
 }
 return Code("session_io")`},
	12: {"tool_batch", "executeToolBatch", "同一协调者负责补位、独占、按序发布和退出前排空", `
 for _,call:=range calls{
  if err:=start(call);err!=nil{return err}
  run,out:=registry.prepare(call,before)
  if run!=nil{out=run(ctx)}
  if err:=settle(call,out);err!=nil{return err}
 }
 return ctx.Err()`},
	14: {"workbench", "edit", "先核对替换次数与字节预算，成功时只写一次", `
 if _,ok:=w.files[path];!ok{return workError("file_not_found")}
 return workError("invalid_arguments")`},
	18: {"fork", "observe", "逐条折叠事件，保留顺序和仍未结算的调用", `
 return true`},
	21: {"sdk_session", "wait", "跨过父回合、子任务和后续回合，保留取消与提交错误", `
 s.mu.Lock()
 idle,failure:=s.idle,s.failure
 s.mu.Unlock()
 if idle==nil{return failure}
 select {
 case <-idle: return failure
 case <-ctx.Done(): return ctx.Err()
 }`},
	22: {"sdk_control", "listAgents", "从根会话投影执行名额、目录顺序和状态", `
 root:=s.lead()
 return fmt.Sprintf("Subagent capacity: running=%d, limit=%d",len(root.children.catalog),root.runtime.childOptions.limit)`},
	23: {"sdk_control", "waitAgent", "订阅和检查不能漏信号，等待不能替下一步认领", `
 if len(s.directory.notices)>0 {return harness.ToolOutput{Text:"{\"timedOut\":false}"}}
 return harness.ToolOutput{Text:"{\"timedOut\":true}"}`},
	24: {"sdk_message", "matchesSpawnDescriptor", "核对首条描述的版本、模式、提供方和标签", `
 return len(rows)>0 && rows[0].Event.Type=="subagent/descriptor"`},
	25: {"sdk_control", "interruptAgent", "只允许祖先中断当前回合，不能直接删除执行记录", `
 address,_:=args["agent"].(string)
 return harness.ToolOutput{Text:"interrupt requested for agent "+address}`},
	26: {"window", "Text", "让模型看到正确的行号和续读位置，区分截断和到末尾", `
 var b strings.Builder
 for _,line:=range w.Lines{fmt.Fprintf(&b,"%s\n",line.Text)}
 return envelope(path,b.String())`},
	27: {"mutation", "Replace", "避免歧义和大规模放大输出，保持换行语义", `
 return strings.Replace(text,old,next,1),nil`},
	28: {"mutation", "publishWithMode", "提交前检查取消，保留原权限，不覆盖并发创建者", `
 return nil,fs.ErrPermission`},
	29: {"mutation", "guard", "写前核对读取记录、文件身份和存在性", `
 return harness.ToolOutput{}`},
	30: {"patch_match", "seek", "每种匹配规则要遍历剩余文本，尾部锚点只检查最后一个候选", `
 if len(pattern)==0{return 0}
 return matchSequence(lines,pattern,0)`},
	31: {"patch_plan", "simulate", "让后续操作读到草稿，失败操作不能污染草稿或真实版本", `
 return instruction{operation:op},harness.ToolOutput{}`},
	32: {"patch_commit", "commit", "首项失败时返回错误，执行一半要给出停下的位置和实际影响", `
 return harness.ToolOutput{Text:"Success. No operations in patch."}`},
	33: {"sdk_directory", "queueStepInputLocked", "用下一步队列的旧长度写入事件，成功后再改变可见状态", `
 s.appendStepInputLocked(message)
 return nil`},
	34: {"sdk_recover", "matches", "必须是非空、同序、同来源、正文未变的一批输入", `
 return len(batch)==len(messages)`},
	35: {"sdk_recover", "lifecycle", "在开步时消费整批认领。区分中断收尾与错误的正常完成", `
 if event.Type=="step/start"{p.open.step++;p.open.stepActive=true}
 return nil`},
	36: {"sdk_files", "projectFiles", "同一项目共用写锁。每个会话单独读版本，写入不能超出两层权限", `
 return project.Session{Store:&s.runtime.files,Config:*s.runtime.fileConfig,Current:func()project.Access{return project.Access{CWD:s.directory.current}}}`},
	37: {"sdk_tools", "repairToolResults", "不再执行工具。为缺失结果补出带证据的错误，写入后再更新历史", `
 return nil,nil`},
	38: {"sdk_native_timeline", "openNativeSDKTimeline", "先取得唯一写权，打开失败立即释放，成功交给写句柄。保留旧格式迁移", `
 log,err:=os.OpenFile(path,os.O_RDWR|os.O_APPEND,0600)
 if err!=nil{return nil,harness.Code("session_io")}
 return &sdkTimeline{native:true,nativeID:id,nativeZstd:compressed,log:log},nil`},
	39: {"sdk_approval", "add", "逐个归并处理器输出。降级结论不能盖住更严的决定", `
 m.rank=sdkHookRank(out.decision)
 m.reasons=[]string{out.reason}`},
	40: {"sdk_approval", "review", "只在拒绝时构造清洁的 HOOK_BLOCKED 反馈，始终保留额外提示", `
 return harness.SDKToolReview{Context:decision.hints}`},
	41: {"sdk_approval", "sdkHookMessage", "一条新消息，多个文本块，来源属于命令钩子", `
 if len(texts)==0{return sdkUserMessage{},nil}
 return directoryMessage(sdkHookSource,texts[0])`},
	42: {"sdk_turn_hooks", "text", "按队列次序拼接已认领输入和本步问题，跳过非文本块", `
 if prompt!=nil {text,_:=prompt.text();return text}
 return ""`},
	43: {"sdk_turn_hooks", "observeHook", "区分开步前、助手答复后、步骤关闭后三个边界，校验所属回合", `
 if !turn.stepActive || !turn.answered{return harness.Code("session_corrupt")}
 return nil`},
	44: {"sdk_turn_hooks", "acceptChildContext", "迟到的回调和结束钩子不得把新输入塞进已关闭的会话", `
 if len(hints)!=0{_ = s.enqueueHookContext(hints)}`},
	45: {"files", "findRoot", "从 cwd 向上逐层查询根标记。标记可以是普通文件，遇错误或取消要停止", `
 return cwd,nil`},
	46: {"files", "group", "两处全局候选共用一个去重组，项目目录的前导 ./ 不可丢失", `
 return dir`},
	47: {"render", "Prefix", "逐字节测试中英文和 emoji。退到码点开头再截断", `
 return s[:max(0,min(n,len(s)))]`},
	48: {"sdk_instructions", "touchedInstructionPath", "只从成功的读写编辑调用里解析 file_path。排除其他工具及无效参数", `
 return call.Function.Name`},
	49: {"compose", "Delta", "区分从未发过、上次撤销、内容相同、已确认删除四种已有状态", `
 if exists{return "replace"}
 return "remove"`},
	50: {"sdk_instructions", "rememberInstructionLocked", "仅将已提交的项目说明放入当前可见历史，冷启动时由投影还原", `
 return`},
	51: {"definition", "policyBit", "分别返回策略值和字段是否合法。用 fallback 处理缺省，拒绝无法辨别的值", `
 return fallback,true`},
	52: {"registry", "addRoot", "按来源的顺序合并候选。先占位再看权限，不能退回同名的宽松定义", `
 for _,doc:=range docs{if doc.Model{s.selected[doc.Name]=doc}}`},
	53: {"definition", "Gestures", "逐块按空白切分，只处理完整的 /name，保留首次出现的顺序", `
 var names []string
 for _,block:=range blocks{names=append(names,strings.TrimPrefix(block,"/"))}
 return names`},
	54: {"registry", "Load", "重读选中位置，拒绝改名或策略收紧，区分模型和用户。重命名时通知索引", `
 origin,ok:=s.selected[name]
 if !ok{return Load{},Missing}
 return Load{Directory:origin.at.dir(),Name:name,Body:origin.Description},""`},
	55: {"content", "Catalog", "比较排序和截断后的摘要与完整性，结合是否发布过和当前可见列表决定是否替换", `
 if published{return nil}
 return &Catalog{Kind:CatalogKind,Form:"catalog",Entries:[]Entry{}}`},
	56: {"sdk_skills", "skillMessagesLocked", "先还原可见目录，再算一次快照。先送目录，只为这批用户明确调用的技能追加正文", `
 return nil,nil`},
	57: {"args", "Args", "拼装两种参数，保留无外部配置的执行方式。通过 prune 识别可以缩小的目录范围", `
 return []string{"--files","--glob="+in.Pattern,in.Path}`},
	58: {"process", "Write", "保留前缀或尾部，记住是否损失过字节。写满之后继续消费所有输入", `
 b.data=append(b.data,chunk...)
 return len(chunk),nil`},
	59: {"render", "parseMatch", "只解析 match 的载荷。保留路径、行号、空文本、换行细节和独立错误原因", `
 return Match{},false,""`},
	60: {"glob", "Sample", "按相对搜索根的第一段建桶。每轮给未空的组各一个名额，最后按组输出并报告覆盖面", `
 return Page{Paths:paths[:min(limit,len(paths))]}`},
	61: {"render", "metadata", "保留完整的路径项或文件组，包含 JSON 开销。只有首项可以突破软预算", `
 return map[string]any{"shape":kind,key:items,"total":total,"truncated":cut}`},
	62: {"sdk_session", "searchTools", "检查插件和 profile，在执行时取得会话当前目录，把两个工具交给注册表", `
 return nil`},
	63: {"store", "Save", "按会话取得目录，独占新文件，写完且成功关闭才返回路径。并发写入同名建议也不冲突", `
 return Ref{Locator:name,Bytes:len(content)},nil`},
	64: {"cleanup", "dropExpired", "只删除受管、属主匹配、严格过期的普通文件。跳过目录、陌生名称和符号链接", `
 return`},
	65: {"retain", "FitText", "从块的预算反推可用的 UTF-16 单元，向前或向后取完整 rune，不能拆开表情", `
 return text[:min(len(text),max(0,budget))]`},
	66: {"retain", "Retain", "先选头部再反向选取尾部。允许切文本，不切图片，不重复同一文本，再按原顺序输出", `
 return Retained{Head:content}`},
	67: {"retain", "Preview", "按最坏情况预留提示，按实际省略量重算。若无可见内容只保留提示，合并相邻文本块", `
 return content`},
	68: {"sdk_spill", "formatTool", "先处理已接受的搜索页，再给通用策略决定是否缩短内联内容。保留工具元数据和回读能力", `
 return out`},
	69: {"list", "Normalize", "去除首尾空白，按序检查重复项，最后才核对并行限制。拒绝变更不能污染旧清单", `
 return items,nil`},
	70: {"schedule", "Apply", "写入整张表，按原顺序应用事件。新回合只清显示，助手重试不计数，普通输入不重置提醒", `
 if kind=="turn/start"{*s=Tasks{}}
 return nil`},
	71: {"schedule", "Excerpt", "完整正文能放下就直接返回。否则保留未完成项附近的整行、编号和省略提示，按 UTF-16 计数", `
 return prefix+"\n"+suffix`},
	72: {"repeat", "Canonical", "递归为对象键排序，保留数组顺序，将参数写为紧凑文本。处理负零、整数属性和特殊字符", `
 return raw`},
	73: {"repeat", "Observe", "区分重置、忽略、换调用、同调用。比较完整输入，阈值命中后才截短用于展示的参数", `
 chain.Count++
 return nil`},
	74: {"sdk_progress", "taskMessageLocked", "检查工具可用和取消状态。到期后生成正文与来源一致的快照，写入事件前不应重置计数", `
 return sdkUserMessage{},nil`},
	75: {"projection", "Replay", "按团队标识和版本校验快照。后续模式仍可切换，首次损坏要保留，禁止跳号后接受写入", `
 b.Enabled=true`},
	76: {"action", "update", "按版本、删除标记和成员权限决定能否执行八种动作，只构造下一份快照", `
 return Task{},fault("TEAM_TASK_STALE_REVISION","stale")`},
	77: {"board", "CheckGraph", "把新快照临时放到图里。跳过墓碑，拒绝悬空、重复和环，遇到已检查完的节点可以直接返回", `
 return nil`},
	78: {"board", "Overlap", "检查相同路径和两种方向的父子关系。完整路径段之后才有边界", `
 return a==b`},
	79: {"execute", "list", "把名字映射到真正的会话，区分未指定和显式 false。过滤后取一页，末页不要再提供游标", `
 return Page{Tasks:[]View{}},nil`},
	80: {"sdk_team", "runTeam", "回到实际根会话，在该根的追加锁下确认调用者、解析目标、执行操作，落盘成功才返回任务视图", `
 return harness.ToolOutput{Text:"{}"}`},
	81: {"registry", "admit", "在锁内按所有者计算活动数。区分明确请求、允许超时接管和控制器缺席，不得给拒绝的调用分配进程", `
 return true,nil`},
	82: {"registry", "Run", "让退出、调用撤销和超时竞争。同一进程至多启动一次，只有可移交的超时才能提前返回", `
 return harness.ToolOutput{Text:"stopped"}`},
	83: {"output", "trim", "先丢完整旧块，只剩最后一块再按字节裁剪，维护容量并标出缺失", `
 return`},
	84: {"output", "take", "按通道整合新增内容，在有缺口时说明完整输出位置，下一次从已消费的位置继续", `
 return ""`},
	85: {"output", "notice", "用整条通知的字节数判断能否直送。已取出的内容在确认交付以前需要暂存", `
 return Notice{}`},
	86: {"sdk_jobs", "runCommand", "从工具实参走到受约束的进程启动。把当前会话和写入回调交给作业服务，重开日志不能接管旧进程", `
 return harness.ToolOutput{Text:"not started"}`},
	87: {"deadline", "runWithDeadline", "为一次工具执行创建有唯一原因的子上下文，等执行函数收尾后再归类。保留调用者自己的取消与正常错误", `
 return next(parent)`},
	88: {"scope", "tick", "只发给当前队首，交付后移除。队列为空时不积攒节拍，也不能唤醒已经退出的读者", `
 return`},
	89: {"schedule", "Send", "更换待触发的最后一个值。把即时发送、延迟发送与关闭分开，回调必须在锁外运行", `
 t.send(value)`},
	90: {"wire", "unpack", "核对 JSON-RPC 版本、请求编号和结果与错误的互斥关系。无效响应不能结算别人的请求。", `
 return f.Result,nil`},
	91: {"wire", "pages", "把同一方法的游标逐页传下去，保留首包元数据并限制无限翻页。不要提前发布部分清单。", `
 return c.call(ctx,method,params)`},
	92: {"host", "PublicName", "按原版公开名约束保留合规名称。清洗或截断时，使用服务名、零字节和未改写的原名计算后缀。", `
 return "mcp__"+server+"__"+raw`},
	93: {"loader", "load", "全量检查在先。对本次请求去重，并且分别报告新登记和已登记项目。校验失败不能留下部分权限。", `
 return harness.ToolOutput{}`},
	94: {"render", "Render", "构造带来源的资源文本，递归处理嵌套二进制字段。不能把未经投影的对象直接转成模型文本。", `
 return wiretext.JSON(value)`},
	95: {"render", "project", "识别业务错误后再做结构校验。模型能读懂的 text 不能替代工具声明的 structuredContent。", `
 return harness.ToolOutput{Text:"ok"}`},
	96: {"http", "events", "处理跨块行、注释、多行数据和目录变更通知。只结算编号相符且有完整事件边界的响应。", `
 return nil,errClosed`},
	97: {"host", "retryTarget", "只能选紧邻的替代连接。必须仍有同名工具并且调用方仍在等待，任何失败都不允许再多等一代。", `
 return nil,remoteTool{},false`},
	98: {"web", "chooseProvider", "找出唯一可用服务，区分指定插件缺失、没有候选和候选有歧义。", `
 return preferred,nil`},
	99: {"http", "redirect", "解析相对地址后再次校验 URL。凭据、跨源和协议降级在第二次 GET 前拦截。", `
 return u,nil`},
	100: {"web", "clip", "遍历码点，在超过 UTF-16 预算的第一个码点前停下。刚好用完预算不算截断。", `
 return text,false`},
	101: {"html", "hidden", "判断隐藏属性和内联样式。不要把含有隐藏子串的普通样式也当成隐藏。", `
 return false`},
	102: {"search", "parseQueries", "把模型属性转成合法的查询列表。保留原文和顺序，拒绝整批非法输入。", `
 return nil,nil`},
	103: {"search", "mergeResults", "按名次和原查询次序合并。去重时保留首次来源，继承服务本身的截断标记。", `
 return results[0]`},
	104: {"search", "excerpt", "先合并空白，优先使用有内容的摘要。缩短时为省略号留位，不拆开表情。", `
 return source.Snippet`},
	105: {"provider", "reserve", "用共享滑动窗口发放名额。等待前释放锁，醒来重算，撤销者不能占用后续预算。", `
 return true`},
	106: {"title", "Next", "记住第一条输入，只在有新输入时取一次。分清现场与重放，首字过大也要消费。", `
 return Candidate{},false`},
	107: {"title", "Fallback", "去掉控制序列、折叠空白、限制词数，再验证 UTF-8 字节上限。", `
 return text`},
	108: {"provider", "Frame", "对齐首条消息的 JSON 字节，保留 HTML 字符和 Unicode 分隔符，包含提示前缀。", `
 return first.Text,true`},
	109: {"provider", "Parse", "首个非空行只拆完整包裹的一至三颗星，清理控制符并按字节截短。", `
 return text`},
	110: {"config", "Allowed", "从实际模型端点取出源，在逗号分隔的宿主授权项里精确匹配。拒绝含凭据的端点。", `
 return true`},
	111: {"log", "Prefix", "计算整个字段的 UTF-8 大小，返回最大连续前缀，保持待发记录不变。", `
 return nil`},
	112: {"log", "Observe", "已落盘事件按序进入待发集合。回执只能移走已确认的连续前缀，断序时停止上传。", `
 return`},
	113: {"config", "List", "按单独的授权开关整理当前模块，排除禁用项和重复包，生成稳定排序的清单。", `
 return nil`},
	114: {"tree", "Max", "取调用工具自己的上限，其次是共享配置，再回落到一层。显式零和交给提供方处理都要保留。", `
 return 1`},
	115: {"tree", "ChildPath", "把名字接到调用者路径后面，兼容根的两种表示，不把 lead 写成前缀。", `
 return name`},
	116: {"sdk_tree", "checkChildSlotLocked", "创建和重新激活共用同一处容量判断。调用者已持有根锁，满额返回标准错误及实际限额。", `
 return nil`},
	117: {"tree", "Order", "实现先序遍历，保留同级出现顺序。使用显式栈，过滤重复编号、空编号、环和孤立记录。", `
 return nil`},
	118: {"tree", "Descendant", "对目录解析出的两个名字核对路径边界。根可以中断后代，同级和自己不允许。", `
 return false`},
	119: {"sdk_child_fork", "descriptorPosition", "沿物理行区分继承历史与本段身份。首行以外的描述必须紧跟已结束回合与继承标记。", `
 return -1`},
	120: {"read", "compatible", "同一标识的两个来源必须具有相同的创建时间、工作位置、父节点和种子状态。缺失的层数按零比较。", `
 return true`},
	121: {"read", "parseLog", "只还原最后一条整行之前的连续前缀。看见跨越缺口的回合结束时拒绝，完整的前缀交给 Recover。", `
 return nil,corrupt`},
	122: {"service", "trace", "沿父链报告已知祖先和第一个缺席者。用相反方向的边恢复有序子树，遇到祖先环应拒绝。", `
 return nil,missing`},
	123: {"projection", "expand", "展开压缩来源区间，拒绝向前引用、交叠和乱序，保存扁平坐标供读取。", `
 return nil,invalidSurface`},
	124: {"projection", "Trace", "按物理行取直接来源、派生和被替换对象。只有被遮住的行才有第一跳与后续替换链。", `
 return Object{}`},
	125: {"projection", "Extract", "按事件类型提取用户正文、工具名与参数、结果和错误码、清单或终止原因。未知数据不写入文档。", `
 return ""`},
	126: {"filters", "Fits", "依据会话范围、可用性、区间边界与非空枚举数量分别累计 SQL 条件和绑定值。", `
 return true`},
	127: {"index", "reconcile", "在一次事务内移除旧磁盘记录、保留未变文本、刷新在线表。只有提交成功后才推进观察代数。", `
 return nil`},
	128: {"search", "Snippet", "剥离高亮标记并折叠空白，优先保留第一次命中，按码点限制两侧省略号和文本总长。", `
 return ""`},
	129: {"search", "rank", "用次数、长度、时间、会话标识和物理行号建立全序。跨会话检索每组只保留最佳项。", `
 return hits`},
	130: {"page", "pageOffset", "只接受本实例和当前请求签发的页码，验证后再检查相关数据是否变化。", `
 return 0, Failure("INVALID_CURSOR")`},
	131: {"command", "Command", "解析程序名并生成独立进程参数。把编码设置和原始命令放进最后一个参数。", `
 return path, []string{command}`},
	132: {"command", "Environment", "隔离两种解释器的启动变量，固定颜色和后台检查开关，保留普通变量。", `
 return env`},
	133: {"sdk_terminal", "terminalReadiness", "让受控提示信号优先，只允许普通发送或 Bash 启动以静默结束等待。", `
 return bashInferredIdle`},
	134: {"command", "Quote", "按原版的外层双引号规则转义，避免转义产生的字符再次被转义。", `
 return command`},
	135: {"command", "Footer", "找到最后一个本次标记并验证完整状态行，允许终端补齐空格，拒绝回显和半行。", `
 return 0,false`},
	136: {"sdk_terminal", "renderTerminalResult", "先按完整字符裁剪正文，再追加对应方言的剪裁说明和状态。丢失开头时单独标注。", `
 return text`},
	137: {"registry", "Parse", "检查名称的首字符与后继字符。分隔处不要裁剪，非法输入整行交还给调用者。", `
 return "","",false`},
	138: {"registry", "resolve", "从目标会话的有效视图中优先选精确名字。按身份匹配别名时保持字典序。", `
 return Definition{},false`},
	139: {"registry", "Query", "保留 SDK 的首个分隔符规则、中文别名与四种内建参数形状。", `
 return Command{},false`},
	140: {"registry", "RunData", "在运行记录里保留配对编号、名称和用户来源。隐藏参数与空参数要能区分。", `
 return map[string]any{}`},
	141: {"builtin", "Feedback", "按脚本空白语义裁剪正文，省略空字段，保留已校验的分类。", `
 return nil`},
	142: {"sdk_commands", "commandResponse", "宿主直接得到执行结果，SDK 多一层命令封装。只对原生日志的非零来源序号换算。", `
 return nil`},
	143: {"markdown", "visible", "识别文本、图片、文件与工具块。说明文字只显示名称、尺寸和字节数。", `
 return "",false`},
	144: {"markdown", "collectTurns", "区分调用和返回的到达次序，隔开不同回合的调用编号和用户输入。", `
 return nil`},
	145: {"markdown", "protect", "区分代码和普通段落，只在折叠层转义包装标签，并闭合悬空围栏。", `
 return body`},
	146: {"arguments", "pretty", "把工具参数按 JavaScript 的字段次序和取值规则渲染为两空格缩进的 JSON。", `
 return s`},
	147: {"http", "Select", "按下载路由检查会话参数和是否包含子树，拒绝路径和歧义的布尔值。", `
 return Selection{},false`},
	148: {"archive", "Header", "只复制可移植的 V4 头字段，缺失的委派深度补零，不混入索引和本机存储位置。", `
 return nil`},
	149: {"archive", "walkSubagents", "显式维护每层余下成员，排除分支和已访问的会话，读失败后马上停止。", `
 return nil`},
	150: {"attachments", "path", "只有可信摘要和安全叶名才能组成归档路径，非法引用不得越出目录。", `
 return "",false`},
	151: {"attachments", "copyFile", "以有界缓冲区复制并校验文件长度和摘要。在写出后检查中断，只有完整读取才可成功。", `
 return nil`},
	152: {"config", "Valid", "校验根的互斥、运行时依赖、持久脚本和预算正值。上限可以低于默认值。", `
 return true`},
	153: {"config", "shape", "从 JSON Schema 递归生成受深度限制的 TypeScript 字段类型。", `
 return "JsonValue"`},
	154: {"compile", "compile", "转换可擦除的 TypeScript，区分当前声明与复制变量，并建立读取闭包。", `
 return program{}, nil`},
	155: {"realm", "retainedKeys", "只接收编译器确认过的名字，拒绝伪造、重复和共享切片。", `
 return received, true`},
	156: {"sdk_ptc", "programCalls", "从冻结参数构造工具调用和日志快照，分配可追踪的子编号。", `
 return nil, nil, nil`},
	157: {"owner", "allowance", "用部署上限裁剪超长请求并按每分钟额度向下取整。", `
 return 0`},
	158: {"tool_batch", "RunSubcalls", "复用有界调度器，保留工具的审批状态、错误和展示元数据。", `
 return nil`},
	159: {"sdk_ptc", "programReply", "保留结构化文件结果、预览和错误，忽略不应进入值的展示字段。", `
 return ptc.Reply{}`},
	160: {"output", "add", "用 JSON 字节数准入文字和图片，截断后不再追加后续条目。", `
 return`},
	161: {"output", "result", "完成剩余文字并保留多块结果，区分静默、截断与程序异常。", `
 return harness.ToolOutput{}`},
	162: {"owner", "Run", "处理程序执行循环、宿主派发、截止时间和堆的取舍。", `
 return harness.ToolOutput{}`},
	163: {"sdk_tools", "readSDKToolResult", "恢复有多个内容块的外层结果，检查调用来源与异常的一致性。", `
 return sdkToolResult{},harness.Message{},nil`},
	164: {"config", "inputIssues", "逐层核对 script、meta、阶段说明、args 与后台开关，把嵌套位置写进错误。", `
 return ""`},
	165: {"config", "metadata", "检查必填文本与允许的字段名，阶段位置用零起点下标。", `
 return "", ""`},
	166: {"engine", "Output", "区分调用者取消、引擎错误和成功，保留错误身份，成功才渲染结果。", `
 return harness.ToolOutput{}`},
	167: {"config", "clip", "只截断结果预览，计出被省略的 UTF-16 码元数。", `
 return text`},
	168: {"config", "Slots", "配置为零才按 Go 调度器并行度推算，正值原样生效。", `
 return c.Parallel`},
	169: {"engine", "reserve", "先检查请求序号和结构，再扣除总额。保留给脚本答复用的原始序号。", `
 return req,nil`},
	170: {"engine", "advance", "在虚拟机中启动或回填一条答复，读出本轮派发、进度和最终结果，限制每段同步执行。", `
 return frame{},unavailable`},
	171: {"structured", "Supported", "检查对象根和可支持的约束，拒绝未知关键字与相互冲突的定义。", `
 return true`},
	172: {"structured", "Check", "对已经过审核的规则递归校验值，要求 oneOf 恰好命中一支，保留字段路径。", `
 return ""`},
	173: {"sdk_workflow", "activeContext", "仅在当前会话有工作流激活时使用其请求上下文，其他情况复用原请求上下文。", `
 return s.runtime.requestContext`},
	174: {"sdk_workflow", "captureStructured", "写入最终结果成功后才保存本次激活的第一个合格对象，撤回失败的外层调用。", `
 return`},
	175: {"sdk_workflow", "structuredGate", "检查已经提交或正在等待外层判定的结果。未封口时仍需执行已有的权限检查。", `
 return prior`},
	176: {"task", "Start", "只为已获准的任务创建工作流，传递取消信号并交由统一作业控制器跟踪。", `
 return "",aborted()`},
	177: {"output", "read", "工作流从结果槽取走一次正文，命令仍按原有规则读取输出增量。", `
 return j.result`},
	178: {"ring", "readFrom", "返回请求位置之后有重叠的块、全流字节终点和是否已经丢失前缀。不要移动模型游标。", `
 return OutputRead{}`},
	179: {"ring", "trim", "先去掉更早的块，再安全裁短唯一的长块。同步维护最早位置与缺口标记。", `
 return`},
	180: {"ring", "retainForReader", "终态先保护模型还没读过的部分，再由第一次消费把环形缓冲缩到结算容量。", `
 j.ring.trim(j.settledLimit)`},
	181: {"events", "matches", "按所有者、组合范围或全部可见性选择收件人，普通会话订阅也能接收无主作业。", `
 return true`},
	182: {"events", "Subscribe", "登记可取消的监听，注销只影响本次订阅，允许重复注销与回调期间退出。", `
 return func(){}`},
	183: {"observer", "Remove", "先检查调用者，再拒绝运行与停止中的作业。已结算时删除索引并只通知一次。", `
 return nil`},
	184: {"storage", "validate", "检查域名、表名、版本、布局和全局值的默认规则。拒绝把空值当作可保存的全局值。", `
 return nil`},
	185: {"facility", "Open", "先占名，再按路由打开后端并加载，失败时关闭句柄、释放占名。", `
 return nil,ErrBackend`},
	186: {"domain", "Update", "在写入队列里读取当前值、运行计算并提交。键不存在或计算失败时不写盘。", `
 return nil,ErrMissingKey`},
	187: {"json", "loadSingle", "校验整表的名称、版本和表形状。只读声明过的表，文件不存在时创建空视图。", `
 return u.spec.empty(),nil`},
	188: {"records", "loadRecords", "按表目录和全局槽判断分文件是否已经接管，必要时才从旧整表迁移。", `
 return u.spec.empty(),nil`},
	189: {"facility", "validateLoaded", "逐条验收读回的值。按域策略选择停止打开，或备份并跳过坏行。", `
 return nil`},
	190: {"domain", "DeleteMany", "在队列里筛出本次确实存在的键，提交一批变更后才能通知观察者。", `
 return 0,nil`},
	191: {"publish", "remove", "先暂存要删的记录，目录同步前遇错就还原。无法确认恢复结果时返回状态未知。", `
 return nil`},
	192: {"domain", "Close", "先拒绝新写，再等已进入队列的操作结束，最后关闭单元并把名字交还。", `
 return nil`},
	193: {"cache", "checkpoint", "检查记录里的会话头和所有行。拒绝缺值、非整数位置和错误的头字段。", `
 return true`},
	194: {"registry", "sameLife", "文件名相同也要核对创建时刻、工作目录和分支标志。忽略格式代次与确切的继承位置。", `
 return true`},
	195: {"registry", "View", "按键、版本、值类型和视图筛选，用最小序号标记结果。没有可见值时不要虚构空快照。", `
 return nil`},
	196: {"cache", "Predecessor", "从前代记录只取标题，核对身份和格式的大小关系。", `
 return c.View(h)`},
	197: {"registry", "Floor", "按所有注册行计算最早要读的事件，保留一条重叠记录。", `
 return 0,true`},
	198: {"registry", "Restore", "验证序列连续，逐行从自己的下一条应用事件，必要时要求完整日志。", `
 return nil,nil,nil`},
	199: {"cache", "Hydrate", "若已加载的检查点在恢复时出错，再从零重建一次。不要掩盖真实日志里的缺口。", `
 return c.registry.Restore(nil,events,0,h)`},
	200: {"sdk_projection_cache", "bindCache", "把内部编号转为持久化编号。按最后一个带继承标志的事件绑定本代缓存。", `
 return`},
	201: {"sdk_projection_cache", "cacheCreated", "把新提交的修复与开头读到的日志合成同一个连续前缀，创建一次流。", `
 return`},
	202: {"session_usage_checkpoint", "Projection", "把累计值与上一笔尝试一起还原，且不与调用方共享可改的指针。", `
 return SessionUsageProjection{totals:s.Totals}`},
	203: {"sdk_projection_units", "foldSections", "按内容下标还原提示段，支持追加、覆盖、撤下、压缩和重建标记。", `
 return v,nil`},
	204: {"stream", "Observe", "按序推进所有行，在计数、回合结束或首次未写事件的截止时间触发保存，缺号时停写。", `
 return`},
	205: {"credentials", "ParseKey", "检查两段记录键的完整文法，让空段或多一道斜线都失败。", `
 return Key(s),nil`},
	206: {"credentials", "Normalize", "按原版 trim 规则去除外部空白，再逐字节检查是否适合 HTTP 头。错误只暴露类别。", `
 return value,nil`},
	207: {"router", "order", "模拟显式指定、账号路由、密钥路由和未知路由四种顺序。", `
 return []string{APIKey,Account}`},
	208: {"router", "originOf", "按协议、主机和默认端口归一化来源，拒绝带用户信息或不支持的协议。", `
 return raw,true`},
	209: {"router", "Authorize", "按顺序逐项解析，处理取消、不可用、格式错误与账号撤销。", `
 return nil,nil`},
	210: {"store", "change", "把读取、变更、校验与发布排入同一写入序列。空修改保留原值，回调发生在提交之后。", `
 return nil`},
	211: {"authorization", "Register", "一个键只登记一次，注销只释放自己登记的一代。", `
 return func(){},nil`},
	212: {"authorization", "Commit", "检查尝试实例与取消信号，在写入前切换到提交阶段。", `
 return a.service.store.Set(a.key,value)`},
	213: {"authorization", "outcome", "区分取消、流程失败、没有提交与授权成功。", `
 return Authorized,nil`},
	214: {"credentials", "PrivateName", "拦截约定的模型引用和宿主明确声明的别名，忽略大小写。", `
 return false`},
	215: {"platform", "platformOrigin", "逐个检查平台与通知服务的来源，去掉默认端口，拒绝用户信息、路径和查询。", `
 return raw,nil`},
	216: {"platform", "loginOrigin", "解析浏览器返回的来源，保留显式的 80，规范化大小写和数字。", `
 return raw,nil`},
	217: {"platform", "mergeCookies", "对有序字段按第一个等号分段，账号层覆盖基础层，保留后续等号。", `
 return override`},
	218: {"platform", "envelope", "同时检查外层和业务层的必填数字，带授权时识别平台过期码。", `
 return nil,nil`},
	219: {"login", "active", "列全占用登录名额的阶段，让成功、失败、取消和过期释放名额。", `
 return false`},
	220: {"login", "loginDeadline", "保留先到的截止时间，避免巨大的有效期转换溢出。", `
 return host`},
	221: {"platform", "browserURL", "只允许预期页面。重写时固定目标来源，保留查询，拒绝片段和用户信息。", `
 return raw,nil`},
	222: {"login", "callbackStatus", "同时核对方法、两个参数的数量、临时值和领取资格，拒绝重复参数。", `
 return "",0`},
	223: {"login", "device", "在一次原子修改中创建或读取设备记录，损坏时终止交换。", `
 return uuid(),nil`},
	224: {"details", "parseProfile", "检查可选身份对象、联系字段和空值，投影时保留原版优先顺序。", `
 return Profile{},false`},
	225: {"details", "parseBalance", "校验两个钱包数组和所有余额，完整保留原文，任一错误让本次读取失败。", `
 return &BalanceResult{Status:"failed"}`},
	226: {"details", "parseNotice", "把合规的通知映射到界面，拦截未知动作、错误日期和缺失的必填字段。", `
 return Notification{},false`},
	227: {"account", "matches", "在取消登录前后核对授权归属。主动退出与旧请求拒绝的生效条件不同。", `
 return grant{},true,nil`},
	228: {"watch", "changed", "合并刷新并逐次累计过期通知。给慢消费者保留最高优先级，写端不能阻塞。", `
 return`},
	229: {"account", "revoke", "把远端登出限制在宿主存活期内。失败时按指数退避，成功就停。", `
 return`},
	230: {"identity", "Apply", "验证目标和生命周期后再设置请求头，拒绝变更目标或已失效的会话。", `
 return nil`},
	231: {"listing", "ModelListingURL", "从合法的部署地址构造绝对目录地址，拒绝缺少主机或夹带身份信息的输入。", `
 return base,nil`},
	232: {"listing", "Parse", "从 JSON 目录读取第一条有效身份记录，保留不能执行的模型供后续判定。", `
 return &Listing{},nil`},
	233: {"listing", "capabilities", "核对协议、输入和输出类型以及容量，保留系统和工具更新的声明。", `
 return Model{},true`},
	234: {"listing", "gateOf", "比较完整语义版本。分清没有要求、要求格式无效和版本不足。", `
 return ""`},
	235: {"listing", "badgeText", "区分空白、不可见字符、控制字符和组合表情，最多允许十二个字素簇。", `
 return raw,true`},
	236: {"resolve", "listed", "在内建模型上应用远端声明，处理省略、降级、图片预算和生成上限。", `
 return base`},
	237: {"resolve", "applyOverride", "先合并输入类型，再检验剩余字段。失败时退回尚未修改的整条模型记录。", `
 return original,true`},
	238: {"resolve", "Resolve", "分别构造可选集合、请求解析集合和拒绝表，保留未列出的内建模型。", `
 return Catalog{}`},
	239: {"cache", "scopeOf", "让目录缓存区分目标地址、认证头名称和授权值，忽略字段的插入顺序。", `
 return [32]byte{}`},
	240: {"cache", "View", "只在首次读取时等待共享请求。取消一个等待者不取消底层请求，切换身份时清空旧目录。", `
 return View{},nil`},
	241: {"cache", "startLocked", "为共享加载分配独立超时，按代次提交结果。失败时保留旧目录，停止后禁止发布。", `
 task:=&fetch{done:make(chan struct{})};close(task.done);return task`},
	242: {"provider_config", "ParseProvider", "验证账号插件的时限、上限和单模型覆盖，拒绝整表替换与嵌入凭据。", `
 return ProviderConfig{},nil`},
	243: {"provider", "Prepare", "拒绝无授权、模型不可用和外部目的地。成功时一起返回请求凭据与能力。", `
 return nil,discovery.Model{},SignInRequired`},
	244: {"provider", "Directory", "从已授权的目录生成公开选项，区分覆写的上下文和默认输出上限。", `
 return nil,nil`},
	245: {"messages_upload_index", "uploadIndexFor", "把认证头名称和值都纳入文件索引作用域，保持旧 API Key 索引可读。", `
 return providerUploadIndex{home:home}`},
	246: {"tool_history", "projectMessageTools", "保留模型能理解的工具变动。遇到不能表示的移除时重建声明表。", `
 return messages,active`},
	247: {"messages_account", "accountError", "对配额失败换用账号错误码，只把真正的认证拒绝交给当前授权的撤销回调。", `
 return code,false`},
	248: {"watch", "BindTask", "登记运行中的账号轮次，把退出信号送到工具阶段，并在结束时注销报告。", `
 return context.WithCancel(parent)`},
	249: {"official", "ParseModels", "逐项验证替换表，补齐输入类型与图片预算，按配置顺序返回独立副本。", `
 return nil,nil`},
	250: {"official", "ParseOfficial", "区分未配置和显式配置，拆开通用选项与模型字段，保证调用者的原值不变。", `
 return OfficialConfig{},nil`},
	251: {"official", "FollowsPublicListing", "用真实来源和补全后的整张有序表判断是否刷新，识别默认端口和细小的属性变化。", `
 return true`},
	252: {"credentials", "ModelAccess", "先验证引用权限，再区分原始空值和清理后的非法值。无效时只保留错误码。", `
 return "","",nil`},
	253: {"official", "Directory", "目录只对已授权者展示，保留主动清空的结果和离线回落的差异。", `
 return nil,nil`},
	254: {"sdk_request_header", "requestHeader", "把显式控制和按模型得到的缺省值组合成请求头，独立标注两个来源。", `
 return sdkRequestHeader{}`},
	255: {"sdk_request_header", "parseSDKControls", "初始化先验证输入，区分省略与显式选择，再执行当前路线的推理限制。", `
 return harness.GenerationControls{},nil`},
	256: {"sdk_official", "officialContext", "从当前模型表恢复窗口和系统指令更新方式，替换表允许收回内建能力。", `
 return`},
	257: {"sdk_request_header", "selectionOfSDKHeader", "从持久化请求头重建选择，只保留用户明确指定的推理强度。", `
 return sdkModelSelection{}`},
	258: {"compose", "Compose", "把多层补丁应用到已有树，分清插入、替换和查无目标。", `
 return nil,0`},
	259: {"compose", "unique", "遍历嵌套分组，同名标识仍占位但失去写入资格。", `
 return nil`},
	260: {"editor", "inherited", "从多层补丁中去掉目标的 config 字段，重算继承值。", `
 return nil`},
	261: {"document", "decodeNode", "按更严格的 YAML 子集读出配置，识别符号而不执行它。", `
 return nil,ErrInvalid`},
	262: {"document", "replace", "让覆盖退回继承值，去掉空行并保留原文档的说明。", `
 return`},
	263: {"document", "remove", "沿着插入列表和修改行反向删除，保住同组其余节点。", `
 return nil`},
	264: {"lock", "holderExited", "校验完整的进程记录，只有确认原进程已退出才接管。", `
 return true`},
	265: {"lock", "Acquire", "原子创建锁、响应等待取消并让释放动作对后继者无害。", `
 return func(){},nil`},
	266: {"editor", "commit", "在文件锁内同步最新状态并拒绝外层覆盖和竞争修改。", `
 return nil`},
	267: {"editor", "apply", "让配置经过校验、激活和协调，任一步失败都不能发布半完成的内存视图。", `
 return nil`},
	268: {"default", "SelectionFrom", "校验提供方、模型和可选强度，生成不保留原对象引用的选择。", `
 return Selection{},nil`},
	269: {"default", "Enqueue", "在启动协程前分配顺序，用独立的结束信号让失败留在本次保存。", `
 out:=make(chan error,1);out<-nil;return out`},
	270: {"sdk_model_host", "choices", "构建供宿主使用的模型选择器，过滤空目录并隔离另一方的故障。", `
 return map[string]any{}`},
	271: {"sdk_model_host", "initializeDefaultModel", "登录后先检查 API 凭据，再保留仍有效的账户模型，否则选第一个可用项。", `
 return nil`},
	272: {"sdk_model_host", "makeChoice", "分开校验主动选取与历史恢复，只让当前目录支持的显式选择生效。", `
 return nil,modelUnavailable`},
	273: {"sdk_model_host", "adoptChoiceLocked", "在步骤边界整体接纳适配器和强度，并只消费一次等待中的选择。", `
 return`},
	274: {"sdk_model_host", "followDefault", "在隐式初始化路径上区分恢复与新建，保住历史明确指定的强度。", `
 return nil`},
	275: {"sdk_compact", "summaryRoute", "从已回答的历史定位摘要适配器，切换提供方后仍使用对应的目录与图片策略。", `
 return sdkSummaryRoute{},nil`},
	276: {"schema", "Form", "筛选可在线配置的子树，没有可编辑字段时隐藏整页。", `
 return nil`},
	277: {"schema", "Project", "按表单裁剪各层，保留符号表达式和字段缺席语义。", `
 return v`},
	278: {"schema", "scrubDefaults", "递归清除表单元数据和容器默认值中的只写内容。", `
 return`},
	279: {"schema", "walk", "遍历对象、数组、字典与所有联合分支，合并同一路径。", `
 return v,present`},
	280: {"path", "Merge", "对象分层合并，数组与叶子值整项替换。", `
 return under`},
	281: {"path", "arrayIndex", "解析严格下标并把末尾位置留给直接追加。", `
 return 0,false`},
	282: {"path", "ApplyPathOp", "让同组路径操作读到前一步的结果，区分对象重置与数组删除。", `
 return current,nil`},
	283: {"path", "Strip", "递归剥离可改字段，保留受保护的兄弟节点。", `
 return raw`},
	284: {"schema", "resolve", "解析必填项、类型、缺省值与数值边界，错误不携带输入。", `
 return v,present,nil`},
	285: {"forms", "Configure", "拒绝同一实例重复登记，并以原注册身份撤销。", `
 return func(){},nil`},
	286: {"forms", "snapshot", "生成脱敏快照并为首次发现、变化、失活和恢复记录正确版本。", `
 return nil,nil`},
	287: {"forms", "write", "在编辑回调里读取最新版本，校验通过再合成完整配置。", `
 return ErrRejected`},
	288: {"import", "sectionName", "按平台路由旧节名，未改名的插件保持原名。", `
 return key`},
	289: {"controller", "Write", "把设置服务的冲突翻译成结构化错误，成功时回读新视图。", `
 return Descriptor{},ErrRejected`},
	290: {"definition", "problemAt", "让结构错误保留每一层组的行号，普通插件的参数留给对应工厂。", `
 return ""`},
	291: {"definition", "inheritedEnabled", "保留确定关闭的优先级，条件表达式只表示未知。", `
 return true`},
	292: {"definition", "Display", "仅在内置预设未命名时翻译一对显示字段。", `
 return row.ID,row.Description`},
	293: {"registry", "compareMetadata", "先比较有值的顺序号，再用预设编号稳定排序。", `
 return 0`},
	294: {"registry", "requested", "将默认值决策与定义查找分开，保留两类失败。", `
 return nil,ErrNotFound`},
	295: {"registry", "start", "把服务和工具挂进当前版本，发生冲突时保留清理路径。", `
 return "未挂载"`},
	296: {"registry", "activate", "让等待依赖的插件重试，失败时释放已启动的插件。", `
 return &record{def:def,broken:"未启动"}`},
	297: {"binding", "Acquire", "锁内定位已挂载的版本并为本次使用留一个引用。", `
 return nil, ErrNotFound`},
	298: {"registry", "collect", "满足三个条件后摘掉版本，在锁外运行回收动作。", `
 return nil`},
	299: {"binding", "ComposeFrom", "从父租约保留相同版本，避免同名再注册改变旧树。", `
 return nil, ErrNotFound`},
	300: {"definition", "Project", "仅在选择事件携带合法字符串时更新投影。", `
 return previous`},
	301: {"binding", "Select", "串行完成回合检查、获取、落盘和引用交接，失败保留旧绑定。", `
 return ErrLocked`},
	302: {"registry", "filteredRows", "递归重建可展示的组结构，不复制叶子配置和动态表达式。", `
 return nil`},
	303: {"tools", "Restrict", "让目录和执行使用同一个收窄后的注册表，原表保持可用。", `
 return r`},
	304: {"sdk_presets", "applyPreset", "根据生效的能力重算委派说明，移除无权限的工具提示并套用角色。", `
 return`},
	305: {"sdk_presets", "restorePreset", "从会话头和选择事件恢复当前绑定，遇到损坏记录停止。", `
 return nil`},
	306: {"reference", "NextPluginMention", "找到下一条合法引用，位置与前端字符串下标一致。", `
 return Match{},false`},
	307: {"reference", "UniqueReferences", "只从用户文本提取插件引用，按包名去重并保留第一份标签。", `
 return nil`},
	308: {"reference", "ExpandPluginReferences", "对选中的引用收集可信字段，限制数量并处理取消。", `
 return messages,nil`},
	309: {"spec", "ParseInstallSpec", "把绝对目录、压缩包、Git 和注册表声明分开，不接收相对路径。", `
 return Spec{},ErrSpec`},
	310: {"spec", "PinnedGitOrigin", "只有完整提交和不含歧义的子目录才能构成可替换来源。", `
 return ""`},
	311: {"spec", "DependencySpec", "把清单里的版本、别名和路径还原成可重装的声明。", `
 return ""`},
	312: {"source", "NormalizeRegistry", "只接受可公开比较的 HTTP 软件源地址。", `
 return "",ErrRegistry`},
	313: {"source", "Plan", "区分没有指定与显式使用本机源，稳定去重并保护私有源。", `
 return nil,ErrRegistry`},
	314: {"source", "ClassifyInstallFailure", "先判断运行结果，再按优先级识别具体诊断。", `
 return "unknown"`},
	315: {"source", "AttributeFailure", "把命令回显和报错行分开，区分仓库主机与软件源。", `
 return "other"`},
	316: {"versions", "NewerVersions", "保留发布时间和标签，按语义版本优先级排序。", `
 return nil,ErrManifest`},
	317: {"versions", "PlanUpdate", "核实替换权限、当前版本和可恢复的包来源。", `
 return UpdateTarget{},ErrUnavailable`},
	318: {"versions", "OfficialTarget", "检查源码树、包名、版本、主入口和全部补丁是否就绪。", `
 return "",ErrUnavailable`},
	319: {"builds", "BlockedBuildNames", "从两种包管理器诊断提取可展示的具体构建项。", `
 return nil`},
	320: {"builds", "RecordPendingBuilds", "保留已同意及已拒绝的记录，只增加真正陌生的项目。", `
 return nil,ErrPolicy`},
	321: {"builds", "ApproveBuilds", "锁内重读策略，任何过期项目都不能导致部分批准。", `
 return ErrStale`},
	322: {"listing", "CatalogNames", "从配置、依赖、发行包和按需目录汇集名称，按首次出现排序。", `
 return nil`},
	323: {"inventory", "DeclaredRows", "识别分组里的声明行，将运行编号与覆盖的其他条目分开。", `
 return nil,nil`},
	324: {"inventory", "AddressEntries", "按受保护模块、所属容器、唯一编号和名称给实例标注写入资格。", `
 return nil`},
	325: {"switch", "SwitchPatch", "只改最后一条匹配覆盖，移除多余开关时保留注释。", `
 return raw,false,nil`},
	326: {"compatibility", "Check", "核实整个清单的格式，再判断宿主平台与 WSL 能否满足要求。", `
 return ErrManifest`},
	327: {"range", "Satisfies", "比较精确版本、区间、预发布、通配、交集和备选范围。", `
 return false`},
	328: {"compatibility", "EvaluateCompatibility", "只在有未满足要求时返回完整问题，并核对当前版本的例外。", `
 return nil,nil`},
	329: {"compatibility", "ValidExemption", "验证完整包名、版本号和运行时三者，拒绝范围和不规范写法。", `
 return false`},
	330: {"compatibility", "ReadCompatibility", "区分缺文件、坏文档与坏记录，隔离无效项并设置可写标志。", `
 return CompatibilityFileState{}`},
	331: {"compatibility", "SetVersionExemption", "在锁内重新检查例外文件，再去重写入或撤销指定运行时版本。", `
 return ErrExemption`},
	332: {"manager", "selectBundle", "核对平台、兼容性和补丁，保留管理器并按原顺序保存选择。", `
 return nil,ErrManifest`},
	333: {"manager", "transaction", "即使应用失败也重读磁盘，报告实际变化与应用阶段。", `
 return Change{},ErrUnavailable`},
	334: {"manager", "RemoveBundle", "卸载前检查本次启动的包和仍被占用的实例，按次序停用再移除。", `
 return Change{},ErrUnavailable`},
	335: {"manager", "identity", "安装记录只允许注册表包名，单个插件只接受实际实例编号。", `
 return nil,""`},
	336: {"sdk_plugins", "pluginAction", "隔离未授权请求，校验字段类型并清除不可展示的目标。", `
 return nil,harness.Code("gateway/bad-request")`},
	337: {"sdk_plugins", "recall", "从本步输入生成独立的插件资料消息，忽略历史上下文和重复提及。", `
 return sdkUserMessage{},nil`},
	338: {"package_lookup", "item", "检查查询返回的是对象还是版本序列，拒绝无法解读的尾项。", `
 return nil`},
	339: {"package_lookup", "ListVersions", "先问有哪些新版，再并发读取有限个详情，保留来源和排序。", `
 return VersionList{},ErrUnavailable`},
	340: {"package_runner", "add", "用限制容量的尾部缓存接收不同长度的输出块。", `
 return`},
	341: {"package_runner", "previousRun", "核对上次运行标记，不能删除活跃或无法解释的记录。", `
 return ErrUnavailable`},
	342: {"package_verify", "restore", "按原文件有无分别恢复，核对空内容、原字节和缺失三种状态。", `
 return nil`},
	343: {"package_verify", "installedName", "区分唯一新增、同版本重装和多项变更，避免猜错目标。", `
 return "",ErrUnavailable`},
	344: {"package_verify", "verifyPackageFiles", "复查实际落盘的直接依赖、声明补丁以及引用的组件。", `
 return nil`},
	345: {"package_verify", "repairPackageTree", "先恢复两份文件，再按原状态修复安装目录，区分修复失败。", `
 return ErrUnavailable`},
	346: {"package_control", "commit", "在独立的控制锁内决定能否从安装转入应用。", `
 return ErrUnavailable`},
	347: {"package_control", "CancelInstall", "取消运行中的请求并等待清理结束，同时保护已经开始应用的包。", `
 return "not-running"`},
	348: {"package_update", "UpdateBundle", "在升级前确认目标，并在热更新失败后尝试恢复原版本。", `
 return UpdateResult{}`},
	349: {"package_install", "install", "用真实子进程构造一次失败重试、磁盘验收和宿主重新加载。", `
 return ErrUnavailable`},
	350: {"sdk_plugin_tool", "pluginDenial", "把宿主的非授权结果还原为本次插件调用的升级错误。", `
 return harness.ToolOutput{}`},
	351: {"tool", "ParseWindow", "先按 JSON 数字校验，再把合法的大偏移量留给切片阶段。", `
 return Window{},false`},
	352: {"tool", "Page", "对一页做投影，同时清理包条目与嵌套行的管理信息。", `
 return ToolPage{}`},
	353: {"sdk_plugin_tool", "runTool", "处理八种操作，保持缺参、查询为空和管理失败的区别。", `
 return harness.ToolOutput{}`},
	354: {"tool_result", "WithNextStep", "只有真正生效时省略下一步，包管理错误可提供更准确的建议。", `
 return ToolChange{Change:r}`},
	355: {"sdk_plugin_tool", "pluginTool", "把模型工具接入当前会话，审批后再按调用上下文执行。", `
 return harness.Tool{Definition:plugin.Specs[0].Definition()}`},
	356: {"hot", "apply", "重组配置，保留没有受影响的实例，让停止和启动都反映在清单上。", `
 return Generation{},ErrUnavailable`},
	357: {"files", "Compare", "读文件身份，保留同一轮的观察结果和待更新清单。", `
 return Comparison{}`},
	358: {"files", "Observe", "在加载结束时重建文件记录，让并发写入留给下一轮。", `
 return`},
	359: {"watch", "CanonicalConfig", "解析最深的现有父目录，把同一位置的两个拼写归一。", `
 return "",ErrDirectory`},
	360: {"watch", "Watch", "登记单一路径、首轮采样和容量为一的信号通道，交给两个协程处理。", `
 return nil,ErrRegistered`},
	361: {"queue", "RunExclusive", "为每次调用分配一个完成信号，串行执行，拒绝重入及关闭后的调用。", `
 return ErrClosed`},
	362: {"graph", "Reach", "按发现顺序去重并遍历多个入口，包括循环引用。", `
 return nil`},
	363: {"graph", "HasOwner", "检查每条实例链能否回到本次受影响的托管项。", `
 return false`},
	364: {"graph", "PlanReplacement", "按文件分类，分别收集推迟原因、要移除的模块和要停止的实例。", `
 return Replacement{}`},
	365: {"graph", "AnalyzeChanges", "排除外部包和内置模块，找出确实依赖这次变更的可达模块。", `
 return nil,nil`},
	366: {"files", "PackageManifests", "只收集允许目录内的现有清单，拒绝把同名前缀目录当成子目录。", `
 return nil`},
	367: {"hot", "resolution", "准备下一份解析表，发现仍被选中的同名包换了实际目录就要求重启。", `
 return nil,true,nil`},
	368: {"hot", "refresh", "在同一份快照上判断是否跳过自动刷新，失败时保留上次成功标记。", `
 return Generation{},ErrUnavailable`},
	369: {"source_reload", "candidates", "从已登记的依赖找出实例，准备整批候选实现，过滤迟到通知。", `
 return nil,ErrUnavailable`},
	370: {"source_reload", "installSources", "按顺序切换已准备的候选实例，启动失败时只恢复已停用的前缀。", `
 return ErrUnavailable`},
	371: {"source_reload", "restoreSources", "复用旧启动函数及旧配置逐个恢复，恢复不了的条目必须标成未运行。", `
 return`},
	372: {"args", "Split", "只拿走 headless 入口，保留第一个属于应用的参数。", `
 return nil,false`},
	373: {"args", "JSONRequested", "逐项扫描有值选项，遇到双横线就结束机器输出选项的识别。", `
 return false`},
	374: {"args", "Parse", "保留 argv 顺序，区分管道、交互输入和选项覆盖，拒绝无效组合。", `
 return Options{}, nil`},
	375: {"args", "ReadTask", "仅在管道分支读 stdin，处理空白、读错误与无效 UTF-8。", `
 return "",nil`},
	376: {"policy", "RenderPolicy", "按当前权限渲染两段说明，读写范围与是否可以提问必须分开。", `
 return Policy{}`},
	377: {"sdk_directory", "recordedPolicy", "按段名与次序检查记录，只复原用于比较的说明，不能从说明授权。", `
 return headless.Policy{}, false`},
	378: {"tools", "selectRoot", "从工作目录与显式物理授权中选出边界，未获准的兄弟目录、链接、缺失授权必须拒绝。", `
 return "","",false`},
	379: {"headless", "validateAdoption", "核对 V4 存储、原始目录、预设头和切换历史，失败时不能写回。", `
 return nil`},
	380: {"projection", "Observe", "跳过旧序号和子会话，按持久事件类型投影，过滤替换型工具结果。", `
 return nil`},
	381: {"projection", "Stream", "直接接收还未聚合的增量，处理空片段、块边界和机器输出模式。", `
 return`},
	382: {"bound", "arguments", "按 JSON 值解析调用输入，语法或数字超限时保留原文。", `
 return nil`},
	383: {"projection", "assistant", "从助手消息抽取可见正文、思考块和用量，无正文的工具步骤不清空已有答案。", `
 return nil`},
	384: {"projection", "addUsage", "把多次请求中的共同数值字段相加，缺一次样本须标记为不完整。", `
 return`},
	385: {"bound", "cut", "遇到多字节字符中间的边界时退回字符起点，只在实际截断时设标记。", `
 return ""`},
	386: {"bound", "bounded", "用一次遍历限制对象键、嵌套值和数组的深度，保留数字等标量。", `
 return nil`},
	387: {"bound", "BoundLine", "先限制每个值，再按实际编码字节数选择保留级别，始终输出完整 JSON 行。", `
 return nil,nil`},
	388: {"projection", "Finish", "只写一次最终结果，保留完整答案，并依据停止原因决定退出码。", `
 return 0,nil`},
	389: {"headless", "oneShotFailure", "只输出允许的启动错误说明，未知异常、路径和原始请求细节统一隐藏。", `
 return ""`},
	390: {"args", "Parse", "在第一个应用词前消费补丁，每个 --patch 只拿一个值，其余参数原样保留。", `
 return Request{Args:args},nil`},
	391: {"args", "validateDump", "区分重复同一选项和多个不同选项，检查应用参数与仅默认层导出的冲突。", `
 return nil`},
	392: {"profile", "profilePath", "先拒绝路径分隔符、保留名和控制字符，再拼接配置根目录。", `
 return filepath.Join(home,"profiles",name),nil`},
	393: {"profile", "normalize", "比较有序列表和配置名，精确迁移旧模板，过滤退役包时不改变其他顺序。", `
 return selected`},
	394: {"profile", "commitReplacement", "发布失败后检查目标是否空缺。有旧目录才恢复，同时保留恢复错误。", `
 return move(fresh,dir)`},
	395: {"layers", "readFile", "仅跳过可选文件的缺席，拒绝非法编码、符号链接和超限输入。", `
 return nil,nil`},
	396: {"layers", "OverlayPaths", "按包、配置、全局、命令行的顺序观察价格，区分缺失、零值与重复覆盖。", `
 return files,nil`},
	397: {"layers", "anchor", "只有新插入的相对或绝对文件名需要变成文件 URL，身份断言保持原文。", `
 return`},
	398: {"dump", "track", "按层末快照记录真实变化，区分同层撤销和跨层改回原值。", `
 return origins,before`},
	399: {"dump", "renderGroups", "只合并相邻的同来源行，分组输出时保持符号表达式与输入次序。", `
 return "",nil`},
	400: {"schema", "projectDefault", "只解析受信任声明中精确匹配的单字段标记，保留普通对象和未知文字。", `
 return value`},
	401: {"include", "visitInclude", "用当前递归路径识别循环，离开分支后允许重复引用，子项不覆盖根目标。", `
 return nil`},
	402: {"schema", "register", "按首次出现的次序复用声明，区分没有声明、受限投影和未知插件。", `
 return "unknownConfig","absent",""`},
	403: {"schema", "entryRule", "先判断是否强制成组，再检查停用状态和必填声明，分清缺席与非法值。", `
 return Row{}`},
	404: {"schema", "patchRule", "按最后一个 ID 找目标，再判断名称和插入操作是否允许套用该目标规则。", `
 return Row{}`},
	405: {"launch", "emitSchema", "分开写文档与诊断，文档不完整或写入失败时返回非零退出码。", `
 return 0`},
	406: {"plugin", "parsePlugin", "只解析管理入口的配置选择器，遇到第一个转交词就停止。", `
 return Request{},invalid`},
	407: {"plugin", "parseVersion", "把包名、运行时版本和同意风险分开读取，拒绝重复项和缺值。", `
 return versionRequest{},nil`},
	408: {"plugin", "ensurePluginProfile", "在持锁后只初始化缺失的清单，不改已有补丁或运行时根文件。", `
 return nil`},
	409: {"plugin", "apply", "只放行当前精确版本，在规则落盘后确认成功，允许撤销历史授权。", `
 return nil`},
	410: {"package_cli", "anchorPathSpec", "切换进配置目录之前，只把明确的相对安装路径锚定到调用目录。", `
 return word`},
	411: {"package_cli", "namedSpecs", "只提取显式安装目标，保留原顺序和原始参数，不把查询当成安装。", `
 return args`},
	412: {"package_cli", "preflightCLI", "仅在有证据的未豁免冲突处提前停止，离线仍检查本地目录。", `
 return nil`},
	413: {"package_runner", "sink", "原样转交当前分片，分流和合流按字节留尾，共用输出端时串行写入。", `
 return io.Discard`},
	414: {"installation", "installationRoots", "按安装树查找第一个有清单的候选，不能越出安装范围或跳过同名普通包。", `
 return nil,nil`},
	415: {"package_cli", "reconcileSelection", "保留已有选择顺序，删除消失的依赖，仅按次序补入新增的插件包。", `
 return after.selected,nil,nil`},
	416: {"package_cli", "activateCLI", "新包全部通过平台与补丁校验后才一次保存，检查失败时保留依赖。", `
 return nil`},
	417: {"package_cli", "forwardCLI", "区分子进程失败、安装后拒绝、修复失败、平台拒绝与成功，按阶段执行恢复。", `
 return 0,nil`},
	418: {"runtime", "Runtime", "保留内置包的相对次序，区分可运行的宿主、外部配置和不支持的组合。", `
 return "",nil`},
	419: {"layers", "bundleLayer", "每个包使用独立的暂存区，所有补丁都成功后才交付这一层，失败可继续下一个包。", `
 return Layer{},nil`},
	420: {"runtime", "dataPatch", "区分纯数据修改和结构修改，按字段检查类型并保留本次已接受的值。", `
 return true`},
	421: {"runtime", "runtimeChanges", "分别组合内置层和完整层。比较最终值，保留目标未出现、名称不符以及后层覆盖的语义。", `
 return nil,0,nil`},
	422: {"runtime", "sessionCodec", "识别两个存储目标的固定目录引用，只把明确允许的编码传给运行时。", `
 return "",false`},
	423: {"sdk_files", "apply", "逐项处理 disabled 和 config。缺席保留旧值，显式 false 恢复启用，新配置整体替换。", `
 return false`},
	424: {"sdk_files", "resolve", "区分模板保留、显式空配置和禁用，按工具插件自身的默认开关判断可见能力。", `
 return nil,nil`},
	425: {"tools", "Restrict", "让可见目录和实际分发表同时缩小，检查未知调用没有副作用，并保留原来的注册表。", `
 return r`},
	426: {"host", "tool", "把一次发布当成不可变对象，保留旧引用，同时识别掉线和按需加载的作用域。", `
 return harness.Tool{}`},
	427: {"host", "publish", "收到完整目录后逐个检查每个会话已加载的名字。断开连接时保留选择，真正下架才忘记。", `
 return`},
	428: {"tools", "parallel", "并行只接受明确的肯定答复。旧定义的分类器不应执行，分类失败时保留独占调度。", `
 return false`},
	429: {"tools", "prepare", "记录准备时是否捕获定义，允许策略拒绝未知名字，在真正调用之前再次核对身份。", `
 return nil, failedTool("not_ready")`},
	430: {"host", "send", "执行已开始时保留原调用的返回值和结果解释规则。目录变化本身不能触发补发。", `
 return harness.ToolOutput{}`},
	431: {"tools", "rejectBinding", "先判断能否从根目录直接调用，再区分只能在程序内部使用的绑定和完全未知的名字。", `
 return toolOutcome{}, false`},
	432: {"tools", "unknown", "分开核对 SDK 的错误类与错误码，以及回到模型的调用标识、错误位和可直接调用的名称。", `
 return toolOutcome{}`},
	433: {"session", "Capabilities", "协议只支持一个版本。把附件服务与当前模型能否收图分开判断，查不到时保留文本通道。", `
 return Fields{}`},
	434: {"session", "SameDirectory", "两侧都能解析才比较真实路径，任一边缺失时成对退回清理后的原路径。", `
 return false`},
	435: {"session", "decodeCursor", "严格解码二元数组，校验时间的安全整数范围与标识，再重新编码比对原文。", `
 return Header{}, nil`},
	436: {"session", "list", "先按时间降序、同刻编号升序排序。跳过不可恢复项和游标之前的位置，用额外一条合格记录判断还有下一页。", `
 return Fields{}, nil`},
	437: {"session", "Content", "链接转为有明确边界的文字。图片处先冲刷文本，任一块失败就丢弃本批的中间结果。", `
 return nil, nil`},
	438: {"model", "Select", "用完整的提供商和模型二元值查候选，失败保留旧值，成功切换时让新模型选择默认档位。", `
 return current, nil`},
	439: {"mcp", "Servers", "先验证整张清单的名字和传输方式，全部成功后才允许挂载。目录只交给本地子进程。", `
 return nil, nil`},
	440: {"server", "receive", "请求编号用于路由，工具编号用于关联。只消费一次，严格承认 allow-once，未知或过期答复不产生授权。", `
 return`},
	441: {"sdk_acp", "observe", "先过滤事件归属，按内容块发送，助手用量跟在这一条消息后面。工具开始和结束用同一个调用标识。", `
 return nil`},
	442: {"server", "close", "取消只通知工作线程停下。先在锁内取得当前任务，再离开锁等待它完成，最后释放会话。", `
 return nil`},
	443: {"rows", "Sections", "按负责注册说明的组件筛选。依赖服务缺失时也撤下说明，保留其他组件和共享源表。", `
 return nil`},
	444: {"rows", "AllowsSkill", "先按技能的提供方区分，再检查共享卡片开关。停用一个提供方不能改变另两类来源。", `
 return true`},
	445: {"sdk_clock", "observe", "分开记最近消息、跨轮最近时间提示和本轮提示。开始新回合时只清除本轮的部分。", `
 return`},
	446: {"sdk_clock", "sample", "先算是否到刷新边界，时钟倒退也重新采样。合并去重两个时区来源，只有唯一报告可直接解释当地时间。", `
 return sdkUserMessage{},nil`},
	447: {"configs", "configs", "列出状态但不抄运行值。先按包名过滤再分页，精确查询用完整条目标识。", `
 return Fields{},nil`},
	448: {"inspect", "dependencies", "从接口签名出发，发现新类型时先标记再继续展开，最后按原目录顺序输出。", `
 return nil`},
	449: {"inspect", "Inspect", "顺序检查提供方、方法、参数形状和目标。保留能让调用者决定下一步的错误类别。", `
 return nil,nil`},
	450: {"sdk_present", "collectPresentation", "逐项核对输入，原路径不能是链接。整批验证成功且调用未取消后才形成待发布结果。", `
 return harness.ToolOutput{}`},
}

// DeepPackage uses Go import-style paths for both the reader and the CLI.
func DeepPackage(index int) string {
	switch index {
	case 443, 444, 447, 448, 449:
		return "internal/appspec"
	case 433, 434, 435, 436, 437, 438, 439, 440, 442:
		return "internal/acp"
	case 390, 391, 392, 393, 394, 395, 396, 397, 398, 399, 400, 401, 402, 403, 404, 405, 406, 407, 408, 409, 418, 419, 420, 421, 422:
		return "internal/launcher"
	case 426, 427, 430:
		return "internal/mcp"
	case 425, 428, 429, 431, 432:
		return "harness"
	case 372, 373, 374, 375, 376, 380, 381, 382, 383, 384, 385, 386, 387, 388:
		return "internal/headless"
	case 378:
		return "internal/project"
	case 356, 367, 368, 369, 370, 371, 410, 411, 412, 413, 414, 415, 416, 417:
		return "internal/plugin"
	case 357, 358, 359, 360, 361, 362, 363, 364, 365, 366:
		return "internal/hmr"
	case 351, 352, 354:
		return "internal/plugin"
	case 338, 339, 340, 341, 342, 343, 344, 345, 346, 347, 348, 349:
		return "internal/plugin"
	case 325:
		return "internal/profile"
	case 306, 307, 308, 309, 310, 311, 312, 313, 314, 315, 316, 317, 318, 319, 320, 321, 322, 323, 324, 326, 327, 328, 329, 330, 331, 332, 333, 334, 335:
		return "internal/plugin"
	case 290, 291, 292, 293, 294, 295, 296, 297, 298, 299, 300, 301, 302:
		return "internal/preset"
	case 303:
		return "harness"
	case 276, 277, 278, 279, 280, 281, 282, 283, 284, 285, 286, 287, 288, 289:
		return "internal/settings"
	case 258, 259, 260, 261, 262, 263, 266, 267, 268, 269:
		return "internal/profile"
	case 264, 265:
		return "internal/atomicwrite"
	case 249, 250, 251, 253:
		return "internal/discovery"
	case 252:
		return "internal/credentials"
	case 231, 232, 233, 234, 235, 236, 237, 238, 239, 240, 241:
		return "internal/discovery"
	case 242, 243, 244, 248:
		return "internal/account"
	case 245, 246, 247:
		return "harness"
	case 215, 216, 217, 218, 219, 220, 221, 222, 223, 224, 225, 226, 227, 228, 229, 230:
		return "internal/account"
	case 205, 206, 207, 208, 209, 210, 211, 212, 213, 214:
		return "internal/credentials"
	case 193, 194, 195, 196, 197, 198, 199, 204:
		return "internal/projection"
	case 202:
		return "harness"
	case 184, 185, 186, 187, 188, 189, 190, 191, 192:
		return "internal/storage"
	case 164, 165, 166, 167, 168, 169, 170, 171, 172:
		return "internal/workflow"
	case 152, 153, 154, 155, 157, 160, 161, 162:
		return "internal/ptc"

	case 143, 144, 145, 146, 147, 148, 149, 150, 151:
		return "internal/sessionexport"
	case 137, 138, 139, 140, 141:
		return "internal/commands"
	case 131, 132, 134, 135:
		return "internal/pwsh"
	case 120, 121, 122, 123, 124, 125, 126, 127, 128, 129, 130:
		return "internal/sessionquery"
	case 114, 115, 117, 118:
		return "internal/agenttree"
	case 110, 111, 112, 113:
		return "internal/delivery"
	case 106, 107, 108, 109:
		return "internal/title"
	case 98, 99, 100, 101, 102, 103, 104, 105:
		return "internal/web"
	case 90, 91, 92, 93, 94, 95, 96, 97:
		return "internal/mcp"
	case 87, 158:
		return "harness"
	case 88, 89:
		return "internal/timer"
	case 81, 82, 83, 84, 85, 176, 177, 178, 179, 180, 181, 182, 183:
		return "internal/jobs"
	case 75, 76, 77, 78, 79:
		return "internal/team"
	case 69, 70, 71, 72, 73:
		return "internal/progress"
	case 63, 64, 65, 66, 67:
		return "internal/spill"
	}
	if index >= 57 && index <= 61 {
		return "internal/search"
	}
	if index >= 51 && index <= 55 {
		return "internal/skills"
	}
	if index >= 45 && index <= 47 || index == 49 {
		return "internal/instructions"
	}
	if index >= 26 && index <= 32 {
		return "internal/project"
	}
	if index >= 21 {
		return "cmd/dsh"
	}
	return "harness"
}

func StartDeep(src, dst string, index int) error {
	ex, ok := Deep[index]
	if !ok {
		return fmt.Errorf("进阶练习可选 04、07、09、12、14、18、21–450")
	}
	name := ex.Name + ".go"
	original := filepath.Join(src, name)
	target := filepath.Join(dst, name)
	source, err := os.ReadFile(original)
	if err != nil {
		return fmt.Errorf("请在仓库的 go 目录运行：%w", err)
	}
	starter, err := ex.Starter(source)
	if err != nil {
		return err
	}
	cfg, err := json.MarshalIndent(map[string]any{"Replace": map[string]string{original: target}}, "", "  ")
	if err != nil {
		return err
	}
	if err = ensureDir(dst); err != nil {
		return err
	}
	if err = writeOnce(target, starter); err != nil {
		return err
	}
	return writeOnce(filepath.Join(dst, "overlay.json"), append(cfg, '\n'))
}
