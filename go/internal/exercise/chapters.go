package exercise

// The initial versions compile but violate a specific observable property.
type Chapter struct {
	Name, Function, Goal string
	initial              string
}

var Chapters = []Chapter{
	{"ask", "Ask", "保留原输入，空白或已取消时禁止调用模型", `return model(ctx,prompt)`},
	{"history", "Chat", "保留旧历史，失败不污染调用方的切片", `
 pending:=append(history,Message{Role:"user",Text:prompt})
 reply,err:=model.Complete(ctx,pending)
 if err!=nil{return pending,err}
 return append(pending,reply),nil`},
	{"call", "Catalog", "按工具名分派，拒绝小数、越界和多余字段", `
 if c.Name=="catalog_status"{return "catalog:ok"}
 return "unknown_tool"`},
	{"loop", "Loop", "执行整批调用并按 ID 回填，留出最后一次模型请求", `
 messages:=append(history,Message{Role:"user",Text:prompt})
 reply,err:=model.Complete(ctx,messages)
 if err!=nil{return history,err}
 return append(messages,reply),nil`},
	{"policy", "Guard", "越权调用不能进入工具体", `return next`},
	{"http", "encode", "保留工具调用和回填 ID，把参数编码为字符串", `
 out:=make([]wireMessage,len(in))
 for i,m:=range in{out[i]=wireMessage{Role:m.Role,Content:m.Text}}
 return out`},
	{"stream", "DecodeSSE", "按空行组帧、按 index 合并，只有终止帧才能交付", `
 scan:=bufio.NewScanner(r)
 for scan.Scan(){
 if scan.Text()=="data: [DONE]"{return Message{Role:"assistant"},nil}
 }
 return Message{},ErrStream`},
	{"trace", "Complete", "在模型边界记录角色、可见工具和调用 ID", `return r.Inner.Complete(ctx,in,defs)`},
	{"store", "Open", "让两个独立的 App 通过同一目录交接", `
 registry,err:=harness.NewRegistry("")
 return harness.App{Model:harness.Scripted{},Registry:registry,Rounds:2,Session:"demo"},err`},
	{"audit", "Inspect", "区分已提交、失败与未闭合的尝试", `
 records,err:=app.Replay(session)
 return Evidence{Committed:len(records)},err`},
	{"window", "Window", "从尾部保留连续完整回合，避免孤立工具结果", `
 var all []harness.Message
 for _,r:=range history{all=append(all,r.Messages...)}
 return all[max(0,len(all)-budget):],nil`},
	{"batch", "ReadBatch", "让两个安全工具同时执行，完成后滚动补位", `
 tool:=harness.Tool{
 Definition:harness.ToolDefinition{Type:"function",Function:harness.ToolSchema{Name:"lookup"}},
 RunCallContent:func(ctx context.Context,_ map[string]any,id string)harness.ToolOutput{
 return harness.ToolOutput{Text:fetch(ctx,id)}
 },
 }
 reg,err:=harness.NewSDKRegistry("",tool)
 if err!=nil{return harness.Result{},err}
 app:=harness.App{Registry:reg,Model:batchModel{},Rounds:2,MaxParallelToolCalls:1}
 return app.RunSDKObserved(ctx,"lookup","demo",harness.SDKTurn{})`},
	{"gate", "EditGate", "只读放行，写入逐次审批，取消和未知动作拒绝", `
 return func(ctx context.Context,call harness.ToolCall,args map[string]any)(*harness.ToolOutput,error){
 return nil,nil
 }`},
	{"edit", "Patch", "构造一次 edit 调用并把错误码返回给宿主", `
 reg,err:=harness.NewSDKRegistry("",w.Tools()...)
 if err!=nil{return err}
 reg.Dispatch(harness.ToolCall{Type:"function",ID:"patch",Function:harness.ToolFunction{Name:"edit",Arguments:"{}"}})
 return nil`},
	{"rpc", "Call", "跳过并转交通知，匹配 ID，检查错误和断流", `
 c.seq++
 if err:=c.out.Encode(map[string]any{"jsonrpc":"2.0","id":c.seq,"method":method,"params":params});err!=nil{return nil,err}
 if !c.in.Scan(){return nil,io.ErrUnexpectedEOF}
 var frame struct{Result json.RawMessage}
 if err:=json.Unmarshal(c.in.Bytes(),&frame);err!=nil{return nil,err}
 return frame.Result,nil`},
	{"sdk", "Drive", "用来源和收据关联用户事件，等待真正的回合终点", `
 var proof TurnProof
 if _,err:=client.Call("initialize",map[string]string{"cwd":cwd,"provider":"scripted","model":"fixture"});err!=nil{return proof,err}
 _,err:=client.Call("session/prompt",map[string]any{"sessionId":"demo","contentBlocks":[]map[string]string{{"type":"text","text":"report 3"}}})
 if err!=nil{return proof,err}
 proof.Accepted=true
 _,err=client.Call("shutdown",struct{}{})
 return proof,err`},
	{"repair", "Repair", "把完成与验收分开，独立运行修复前后的 Go 测试", `
 w:=harness.NewWorkbench()
 reg,err:=harness.NewSDKRegistry("",w.Tools()...)
 if err!=nil{return err}
 app:=harness.App{Model:model,Registry:reg,Rounds:6,Session:"demo"}
 _,err=app.RunObserved(ctx,prompt,"",observe)
 return err`},
	{"fork", "ReviewFork", "只统计继承边界后补出的工具结果，不得重试", `
 _,err:=harness.BuildForkSeed(input)
 return nil,err`},

	{"spawn", "StartChild", "启动前预留名字，发布失败时交还名额", `
 name:="agent-1"
 if requested!=nil{name=*requested}
 err:=admit(ctx,name,prompt)
 return harness.Activation{Kind:"activation",Name:name},err`},
	{"delivery", "Deliver", "按来源收齐通知，识别重复、缺失和取消", `
 if len(started)==0{return nil}
 select{
 case <-ctx.Done(): return ctx.Err()
 case notice:=<-in: return handle(notice)
 }`},
	{"tree", "Observe", "把启动、子任务终点和父会话实际接收的通知按 ID 联结", `
 var f treeParams
 if json.Unmarshal(raw,&f)!=nil{return ErrTreeMismatch}
 if f.SessionID!=p.Root{return nil}
 if method=="session.status"{p.Idle=f.Status=="idle"}
 if method=="session.event" && f.Event.Type=="turn/end"{p.Turns++}
 return nil`},
	{"roster", "Inspect", "区分持久目录与在途名额，按登记顺序列出根和孩子", `
 return Capacity{Running:len(r.Catalog),Limit:r.Limit}`},
	{"wake", "Wait", "等待下一步输入，只观察，不认领，支持超时和取消", `
 if len(b.Claim())>0{return false,nil}
 return true,nil`},
	{"followup", "RouteFollowup", "先找本树成员，再按存活状态分派，重开前核对创建记录", `
 for _,member:=range r.Catalog{
  if member.Name==address {return DeliveryPlan{ID:member.ID},nil}
 }
 return DeliveryPlan{},ErrNoMember`},
	{"interrupt", "Interrupt", "校验调用者，只取消指定回合，保留其他工作和后续续接", `
 if stop:=t.Cancel[target];stop!=nil{stop(context.Canceled)}
 return nil`},
	{"page", "ReadPage", "按来源行号、行数上限和 UTF-8 字节预算切出一页，计算续读位置", `
 if offset<1||offset>len(lines){return Page{},nil}
 return Page{First:offset,Lines:lines[offset-1:]},nil`},
	{"literal", "LiteralEdit", "先数不重叠匹配，拒绝歧义，保持替换文本的字面值", `
 return strings.Replace(before,old,next,1),nil`},
	{"publish", "PublishNew", "先写同目录草稿，完整关闭后才创建目标，拒绝覆盖", `
 if !filepath.IsLocal(name)||name=="."||filepath.Base(name)!=name{return fs.ErrInvalid}
 data,err:=io.ReadAll(src)
 if err!=nil{return err}
 return dir.WriteFile(name,data,0600)`},
	{"observe", "CheckFile", "区分未读、读到不存在与读过具体版本，拒绝过期写入", `
 if seen[path]==current{return ""}
 return "FS_NOT_OBSERVED"`},
	{"match", "FindLine", "整段优先精确匹配，再放宽空格，明确末尾锚点", `
 for i,line:=range lines{if strings.TrimSpace(line)==strings.TrimSpace(want){return i}}
 return -1`},
	{"preview", "Preview", "预演重复路径，汇总拒绝，错误时不向提交阶段交付任何操作", `
 var ready []PreparedFile
 for _,op:=range ops{ready=append(ready,PreparedFile{Kind:op.Kind,Path:op.Path,Before:files[op.Path],After:op.New})}
 return ready,nil`},
	{"commit", "CommitFiles", "区分已经完成、当前失败与未执行，不能偷偷重试", `
 var r FileReport
 for _,change:=range ready{
  r.Err=publish(change)
  r.Done=append(r.Done,change.Path)
 }
 return r`},
	{"relay", "EnqueueRelay", "日志成功后更新内存，再唤醒等待者。失败保持原样", `
 in.Pending=append(in.Pending,id)
 wake()
 return persist(len(in.Pending)-1,id)`},
	{"reclaim", "ReturnClaims", "先检查两条队列，把还没有归还的消息按原顺序放回", `
 if len(claimed)>0{return claimed[:1]}
 return nil`},
	{"prefix", "InspectCut", "区分尚未开步、已开步和部分已记。拒绝不可能的次序", `
 return TailRepair{History:recorded,Requeue:claimed},nil`},
	{"worker", "NewWorker", "复用项目，分开观察记录和写入授权", `
 return lead`},
	{"outcome", "CloseCalls", "按原调用顺序补齐未结结果，保留开始过的调用序号", `
 var out []MissingResult
 for _,call:=range attempts{out=append(out,MissingResult{ID:call.ID,Code:"TOOL_NOT_STARTED"})}
 return out`},
	{"lease", "WithOwnership", "取得写权后才能修复。成功和失败都要释放", `
 if err:=repair();err!=nil{return err}
 release,err:=acquire()
 if err==nil{release()}
 return err`},
	{"verdict", "MergeReviews", "分别合并结论、同级理由和全部提示。不能让最后一个处理器决定一切", `
 var report HookReport
 for _,out:=range inputs{report.Action=out.Choice;report.Reason=out.Reason}
 return report`},
	{"redact", "ReviewWrite", "先判执行权，再审查结果。拦截后重新构造结果，记得检查审查期间的取消", `
 result:=write()
 if reason:=inspect(result.Text);reason!=""{result.Text=reason}
 return result`},
	{"hints", "PublishBatch", "先按调用顺序提交，只为成功提交的前缀收集提示。每个工具一组", `
 for _,id:=range order{
  if err:=commit(id);err!=nil{return err}
  if len(hints[id])!=0{if err:=enqueue(hints[id]);err!=nil{return err}}
 }
 return nil`},
	{"propose", "ProposeInput", "先取走本批，再检查正文。把当前快照和新提示放在已通过的输入后", `
 allowed,hint:=check(user)
 *queue=nil
 return ProposedInput{Enter:allowed,Checked:user,Messages:[]string{user,hint}}`},
	{"stopping", "ContinueAfterStop", "检查前后都读收件箱。预算耗尽时拒绝新增，传播入队错误", `
 if blocked,reason:=stop(); blocked{_ = enqueue(reason)}
 return false,nil`},
	{"residency", "OnLifecycle", "只向仍在运行的这一代子会话追加启动提示，写入与关闭互斥", `
 return func(texts []string)bool{
 visit.mu.Lock()
 defer visit.mu.Unlock()
 visit.pending=append(visit.pending,texts)
 return true
 }`},
	{"roots", "InstructionDirs", "从当前位置向上查标记，从最近的项目根向下返回。区分未找到和查找失败", `
 return []string{cwd},nil`},
	{"siblings", "GuideFiles", "每个目录单独去重，两处全局说明共享一组。保留原文和输入顺序", `
 seen:=map[string]bool{}
 var kept []GuideFile
 for _,doc:=range files{if !seen[doc.Body]{kept=append(kept,doc);seen[doc.Body]=true}}
 return kept`},
	{"budget", "FitRule", "把外框也计入预算，保留尽可能长的有效 UTF-8 前缀", `
 return text[:min(len(text),max(0,maxBytes))],true`},
	{"touched", "BelowCWD", "只采用成功且未取消的三种工具结果。取后代目录并按第一次出现的顺序去重", `
 var dirs []string
 for _,call:=range calls{dirs=append(dirs,call.Path)}
 return dirs`},
	{"refresh", "ReviseGroup", "先暂存本组变化。遇到无法判定的文件就放弃本组，区分新增、替换、撤销和不变", `
 var out []Revision
 for _,doc:=range group{if doc.Old!=doc.Current{out=append(out,Revision{doc.Slot,"replace"})}}
 return out`},
	{"visible", "RuleAfterResume", "只回放仍可见的事件，先问有没有基线，再问基线身份和版本", `
 if len(history)>0&&history[len(history)-1].Version==version{return "none"}
 return "replace"`},
	{"front", "SplitSkillHeader", "只在首行和完整闭合行识别三横线。保留正文中的分隔线及换行", `
 h,b,ok:=strings.Cut(strings.TrimPrefix(raw,"---\n"),"---")
 return h,b,ok`},
	{"winner", "PickSkill", "同名先比来源，再看模型权限。同优先级保留第一个", `
 for _,doc:=range docs{if doc.Name==name&&doc.Model{return doc,""}}
 return SkillSummary{},"SKILL_NOT_FOUND"`},
	{"gesture", "GestureNames", "只读本批用户输入。匹配完整词，分块不粘连，跨块保序去重", `
 var names []string
 for _,m:=range batch{for _,block:=range m.Blocks{names=append(names,strings.TrimPrefix(block,"/"))}}
 return names`},
	{"lookup", "LookupSkill", "按索引读指定位置，新名称不得冒用旧名。读前、读后各检查一次模型权限", `
 doc,ok:=read(index.From)
 if !ok{return "","SKILL_NOT_FOUND"}
 return doc.Body,""`},
	{"catalogue", "PublishSkills", "分清是否发过、现在可见、这次是否完整。确认撤回也要更新", `
 if len(next.Rows)==0{return "skip"}
 return "first"`},
	{"rescan", "RescanSkills", "检查实际落盘的路径和文件层级，回执是否被拦不影响这个判断", `
 return w.ReceiptOK`},
	{"argv", "GrepArgs", "把模式和可选过滤器各放进一个参数，用分隔符保护目录。保留空格的搜索含义", `
 return []string{"--json",pattern,root},true`},
	{"exitcode", "InspectExit", "先判中止与失败，再判原始字节是否完整。区分搜索成功、没有匹配与模式错误", `
 if r.Exit!=0{return "SEARCH_FAILED"}
 return "parse"`},
	{"record", "DecodeHit", "用结构体区分缺字段、空文本和非文本。保留行号与缩进，单独标记非匹配事件和解析失败", `
 if strings.Contains(raw,"match"){return SearchHit{Text:raw},"keep"}
 return SearchHit{},"skip"`},
	{"sample", "SpreadPaths", "满页才采样，按第一次出现的顶层条目分配名额，输出时按组拼接", `
 return paths[:min(len(paths),max(0,limit))]`},
	{"card", "BoundCard", "以序列化后的字节数计费。保留完整路径及第一项，继承正文已有的截断信息", `
 return PathCard{"paths",page,false,len(page)}`},
	{"locate", "RepairAction", "区分定位和观察。只信相同路径的成功读取，已有观察还要检查版本", `
 for _,r:=range results{if r.Path==path{return "edit"}}
 return "grep"`},
	{"locator", "SuggestedName", "把建议名变成一个路径段，区分点、空名称、波浪线、分隔符与非 BMP 字符", `
 return strings.ReplaceAll(raw,"/","_")`},
	{"expire", "ExpiredFiles", "先核对目录可信，再挑严格早于截止点、由存储服务管理的普通文件", `
 var names []string
 for _,e:=range entries{if e.Modified<=cutoff{names=append(names,e.Name)}}
 return names`},
	{"units", "MeasureText", "区分 UTF-8 字节和 UTF-16 单元，按每四个单元向上取整，再加每块固定费用", `
 return TextMeasure{len(text),len(text),len(text)/4}`},
	{"ends", "KeepEnds", "为开头和结尾分别分配额度，按完整字符扩展，在剩余文本上计算省略的字节数", `
 n:=min(len(text),budget)
 return Bookends{Head:text[:n],Missing:len(text)-n}`},
	{"footer", "PlanNotice", "区分读结果、无需保存、保存失败、地址过长和只够展示地址。为首尾之间和末尾的说明预留预算", `
 _,ok:=save()
 if !ok{return ResultPlan{Action:"inline"}}
 return ResultPlan{"ends",cap}`},
	{"reopen", "FinishPage", "先确认检查接受了结果。需要保存时传入完整清单，失败仍应给出已取得的页面和缩小范围的提示", `
 path,_:=save(r.Page)
 return r.Page+"\nread "+path`},
	{"checklist", "ReplaceList", "复制一份新列表，清理空白后再去重。末项错误也要保留上一次清单，空列表表示主动清空", `
 return append(old,proposal...),true`},
	{"turnscope", "Advance", "区分界面清单和提醒进度，只有完整的助手消息增加次数，任务被替换或提醒已交付才重置", `
 if kind=="turn/start"{return TodoClock{}}
 c.Replies++
 return c`},
	{"excerpt", "AroundOpen", "预留提示文字所需的空间。从首项未完成任务开始，考虑相邻前项、后续项和剩余前项", `
 return 0,len(cost)`},
	{"keyorder", "SameCall", "把合法的参数对象解码后再编码。对象内部换序仍然等价，数组换序和改变字段类型应区分", `
 return a==b`},
	{"streak", "Hit", "成功的等待先清计数，排除项不计数也不打断。同一调用达到指定次数才提醒", `
 s.N++
 return s,"gentle"`},
	{"twoclocks", "NextInput", "已接受的步骤先保留结果和收件箱，再检查是否需要附加清单提示。工具隐藏时不能提醒", `
 return append([]string{"todo-reminder"},results...)`},
	{"teamflag", "BoardChoice", "分开处理继承历史、旧任务、显式开关和新建默认值。只有首次应用默认值才补写", `
 return defaultOn,defaultOn`},
	{"claim", "ClaimTicket", "先比较预期版本，再核对归属和依赖。拒绝时返回原任务，接受才更新版本", `
 current.Owner=who
 current.State="in_progress"
 current.Revision++
 return current,"OK"`},
	{"blockers", "BlockerLoop", "检查候选依赖里有没有一条间接路径回到自己，不能改写旧图或误判共同依赖", `
 for _,dep:=range proposed{if dep==id{return true}}
 return false`},
	{"scopes", "RiskyWriters", "区分完整路径段、前缀和同一任务。对另一个正在写的任务最多告警一次", `
 return nil`},
	{"taskpage", "ReadyPage", "先过滤再算偏移。多看到一条才返回下页游标，编号使用原表位置", `
 return []int{cursor+1},cursor+limit`},
	{"shared", "Take", "在同一把锁下做版本检查、写入与发布。只有存储确认后才能把结果交给下一个调用者", `
 return "OK"`},
	{"jobslot", "ChooseJob", "只数本会话的活动作业，分清后台拒绝、前台直跑、预登记和显式后台四种走法", `
 return "direct"`},
	{"handoff", "CommandEnd", "对照进程状态和停止原因。到期可移交原进程，取消必须清理，已经退出就只收结果", `
 return "kill",""`},
	{"jobtail", "KeepOutput", "按字节计算预算，先逐批淘汰旧块，只剩一个超大块时才修复 UTF-8 起点", `
 return chunks,false`},
	{"jobcursor", "ReadDelta", "分开消费两个输出通道，记录新的读取位置。等待结束不等于进程结束", `
 return "",after`},
	{"jobnotice", "RouteCompletion", "先检查谁会带走结果，再判断完整通知能否装下，最后按空闲状态和预算决定是否唤醒", `
 return "next-turn",true`},
	{"jobreopen", "ReopenJobs", "只恢复已入账的通知。注册、结束、待投递和进程控制权不能互相推出", `
 return nil,true`},
	{"toolclock", "DeadlineResult", "只在装入策略且本次期限最先到达时替换结果。返回前必须等执行者完成清理", `
 return "TOOL_TIMEOUT",budget`},
	{"ticks", "DistributeTicks", "按到达顺序安排等待者。没人等时丢掉节拍，关闭时结束余下所有读取", `
 return nil`},
	{"burst", "DeliverBurst", "处理一组按时刻到达的更新。分别计算防抖、节流补发和只取首项，释放时清掉尾项", `
 return updates`},
	{"rpcpair", "MatchReplies", "按请求编号取回结果。通知、迟到响应和重复响应都不能抢走下一个请求的位置。", `
 return replies`},
	{"mcpcursor", "GatherPages", "按游标收齐全部页面。相邻响应的游标和数据同时重复时停下，错误或超过 64 页则不交付半张清单。", `
 return pages[0].Items,true`},
	{"toolname", "ExposedName", "给工具加上服务命名空间。原名不合法或过长时保留可读前缀和可复算的短后缀，避免名称碰撞。", `
 return "mcp__"+server+"__"+raw`},
	{"mcpload", "LoadSelection", "先检查所有原名再登记。只改变发起加载的 Agent 的状态，本步使用旧快照，下一步才看见新工具。", `
 for _,name:=range names{loaded[name]=true}
 return names,nil,true`},
	{"blobview", "ResourceView", "递归生成模型可读副本。把每个字符串 blob 换成长度摘要，保留正文和输入对象。", `
 return value`},
	{"mcpschema", "CheckReceipt", "处理远端请求失败、业务拒绝和输出校验错误。只有成功并满足声明的结果才能作为有效值。", `
 return "ok"`},
	{"mcpstream", "ReadEvent", "从分块字节中收集 SSE 数据行。只在空行提交完整事件，跳过通知和其他请求的响应。", `
 return "",false`},
	{"reconnect", "RetryDecision", "区分确定拒绝、执行结果未知和资源读取。只有明确被拒的工具调用能等候下一代连接再发一次。", `
 return refused`},
	{"webroute", "ChooseWeb", "显式选择必须匹配，默认路线只能从可用服务中挑选。路由缺失或有歧义都不能发送请求。", `
 return preferred`},
	{"webhop", "NextWebPage", "把跳转目标相对当前页展开。每次检查协议、主机、端口、身份字段和剩余跳数。", `
 return location`},
	{"textcap", "WebPrefix", "按 UTF-16 的单位数截断，在 Go 字符串里只用合法的 UTF-8 字节下标切片。", `
 return text,false`},
	{"webvisible", "VisibleWebText", "沿节点树递归。不可见的父节点使整棵子树都跳过，不能把脚本拼进模型提示。", `
 return root.Text`},
	{"queries", "PrepareQueries", "先验证原始数量和每个查询，再按第一次出现的顺序去重。失败时不能发出部分请求。", `
 return raw,true`},
	{"rankmix", "InterleaveLinks", "按名次交错合并每组链接。记录已见链接，只有漏掉新的链接时才报告截断。", `
 return nil,false`},
	{"webquote", "QuoteSource", "把摘要和原摘录分开。给模型缩短摘要，保留界面显示的原摘录。", `
 return snippet,summary`},
	{"webslot", "RequestSlot", "用最近一秒的请求起点判断能否发送。等待和撤销都不能提前扣除名额。", `
 return starts,0`},
	{"firstprompt", "PickPrompt", "从事件流找出第一条可见的人类输入。已有标题时不自动重命名，没有输入返回 -1。", `
 return 0`},
	{"shorttitle", "ShortTitle", "按空白分词并合并成单个空格，再按字节截断，保留完整字符。", `
 return text`},
	{"titleframe", "FrameTitle", "把一条原生序号和未改写的输入装进 JSON 数组，计入提示前缀后再决定能否发送。", `
 return text,true`},
	{"titleanswer", "AcceptCaption", "只接受正常结束的纯文本首行，去掉成对的双星号，失败保留本地标题。", `
 return output`},
	{"logscope", "AllowLog", "只信宿主明确允许的源。主机、协议、端口必须匹配，路径和星号不代表授权。", `
 return true`},
	{"logbatch", "LogPrefix", "从第一条未确认事件开始装入连续前缀，计入逗号和结束序号的十进制位数。", `
 return len(sizes)`},
	{"logack", "ConfirmedLog", "仅接受相同会话、相同格式且在确认事件之前的序号。乱序回执只能前进。", `
 return -1`},
	{"packages", "ActivePackages", "筛除未运行的模块，按名称和版本组合去重并排序。不要把目录装进线上字段。", `
 return nil`},
	{"depth", "NextDepth", "根从零开始。工具设置优先于共享上限，空设置取一，由提供方控制时不在宿主拒绝。", `
 return 0, true`},
	{"agentpath", "NameBranch", "把本地名字接到父路径。根的直接孩子省略 lead，交给模型的是完整路径。", `
 return name`},
	{"treeslot", "CanActivate", "激活名额整棵树共享。正在运行的目标只需要追加消息，重启一名成员才需要新名额。", `
 return true`},
	{"preorder", "CatalogWalk", "从根逐层查找目录。按兄弟登记先后做先序遍历，跳过重复编号和无法到达的记录。", `
 return nil`},
	{"stopbranch", "MayStop", "只有祖先能请求停止活跃后代。比较完整的路径段，区别 price、price2 和 price/math。", `
 return true`},
	{"forkowner", "BranchIdentity", "寻找分支真正拥有的身份。已结束回合接继承标记才能开始新段，普通恢复标记不能替换身份。", `
 return -1`},
	{"twosources", "PreferObservation", "把同名的在线状态与磁盘记录合并。比较不可变身份，保留两个来源标记。", `
 return "missing", false`},
	{"readtail", "ClosingEvents", "只读打开时，从剩下的未完成边界生成结束顺序。已经在运行的会话暂时不补。", `
 return nil`},
	{"familytrace", "TraceParents", "沿父指针由近及远查找，区分已经到根、缺少上一级和成环。", `
 return nil,"missing"`},
	{"surfaceorder", "ReplaceSpan", "以当前可见顺序确定左右端，保留外侧节点，替换区间必须全部出现在来源里。", `
 return nil,false`},
	{"causechain", "FollowReplacements", "从原始行沿直接替换边走，不跟随仅引用了原文的旁支。", `
 return nil`},
	{"extracttext", "IndexWords", "逐块选取正文和工具调用。未知内容和推理不进入索引，目录保持可追踪。", `
 return ""`},
	{"querycost", "FitsWhere", "计算范围端点、枚举值和会话限定实际占用的条件与参数，分别检查两个上限。", `
 return true`},
	{"mirrorindex", "IndexLocation", "决定命中的文档由临时表还是持久表提供，同时清理过期副本。", `
 return "",false`},
	{"hitwindow", "MarkedExcerpt", "按 Unicode 码点为命中词分配左右空间。省略号也算一个位置。", `
 return ""`},
	{"bestmatch", "BestDocuments", "针对每个会话选出最能说明结果的一条文档，再按同一规则跨会话排序。", `
 return nil`},
	{"pagebound", "ContinuePage", "用请求和数据版本依次决定能否继续。先拒绝错用，再报告过期。", `
 return 0,"invalid"`},
	{"shellscope", "ChoosePowerShell", "按是否沿用终端分出两条执行路径。新进程带上非交互开关，脚本始终是一个参数。", `
 return nil`},
	{"shellenv", "PowerEnv", "从已过滤的环境中去掉 Bash 专用提示符，覆盖颜色开关，避免宿主值覆盖固定设置。", `
 return env`},
	{"readyproof", "PowerInput", "区分可写入启动脚本与启动已经完成。前者受行规程影响，后者要求真实的受控提示。", `
 return "wait"`},
	{"shellquote", "QuotePowerScript", "把多行脚本编码为一个物理输入行，保留美元符、双引号、反引号与换行的原意。", `
 return body`},
	{"shellfooter", "ReadPowerFooter", "区分回显与真正的结束状态，只在本次标记后的十进制非负数和换行都到齐时提交。", `
 return 0,false`},
	{"shellresult", "PowerOutput", "按 UTF-16 预算裁剪正文。把退出状态和下一次是否新开终端分别交给调用者。", `
 return text,false`},
	{"slashline", "RawSlash", "识别斜杠后的小写 ASCII 名称，保留从分隔符开始的所有字符。", `
 return "","",false`},
	{"cmdscope", "VisibleGoal", "先用局部定义遮盖同名全局命令，再按真实身份选中文别名。", `
 return ""`},
	{"queryroute", "CommandRoute", "对已解析的内建名称和参数做 SDK 路由。让没有资格的输入回到普通消息通道。", `
 return "prompt"`},
	{"cmdpair", "PairCommand", "按命令编号匹配完成事件，拒绝凭到达顺序领取别人的结果。", `
 return "",false`},
	{"feedback", "FeedbackEntry", "区分空白命令和允许空白的反馈表单，正文只进入反馈记录。", `
 return nil,false`},
	{"cmdreceipt", "CommandStage", "把原生回执、SDK 即时完成和需要等待回合的命令分开。", `
 return "wait"`},
	{"viewblocks", "ExportBlocks", "只提取可见文字和附件说明，移除推理块并留下工具调用标记。", `
 return "",false`},
	{"toolpairs", "ResultOrder", "让逆序返回的结果回到本回合的原调用位置。", `
 return nil`},
	{"mdfence", "ResultFence", "找出输出里连续反引号的最长长度，给整段内容选择更长的围栏。", `
 return 3`},
	{"argorder", "DisplayKeys", "保留普通字段首次出现的位置，数字索引按数值排在前面。", `
 return nil`},
	{"exporthead", "ExportResponse", "先决定状态码再决定是否发送正文，失败的 HEAD 也只能带响应头。", `
 return 200,true`},
	{"rawprefix", "ExportPrefix", "只输出已提交的事件，给查询器补出的恢复事件留在内存里。", `
 return rows`},
	{"exporttree", "ExportChildren", "按先序加入子任务，排除独立分支与重复编号。", `
 return nil`},
	{"assetkey", "ArchiveKey", "图片按内容标识去重，文件还要保留显示名称。", `
 return ""`},
	{"zipfinish", "ArchiveDecision", "把对象缺失、读到一半损坏和正常完成分别交给清单、失败和发布逻辑。", `
 return "publish"`},
	{"ptcroot", "PublicEntry", "区分放进程序的工具与直接公开给模型的入口，拒绝同时启用两种根。", `
 return nil`},
	{"ptctype", "BindingType", "保留参数类型和可选性，让工具调用者能照着声明构造对象。", `
 return ""`},
	{"ptccopy", "ScopeInputs", "计算新程序从旧作用域接收的名字，排除本次重新声明的变量。", `
 return nil`},
	{"ptcretain", "AfterProgram", "保存已初始化的绑定，遇到尚未完成的重新声明时保留旧值。", `
 return nil`},
	{"ptcfreeze", "FreezeArgs", "在发出调用的瞬间记录参数，隔开之后发生的嵌套修改。", `
 return arg, true`},
	{"ptclimit", "CallAllowance", "按生效时间预算算子调用额度，小数部分向下取整，失败也计一次。", `
 return 0`},
	{"ptcready", "ReadyPrefix", "让后完成的第一项解除阻塞，按发起次序提交已就绪的连续部分。", `
 return nil`},
	{"ptcvalue", "ReadValue", "分开放入程序的结构值与显示给读者的文字，错误只给拒绝分支。", `
 return 0, "", false`},
	{"ptcbytes", "InspectPrefix", "计算序列化后还装得下的完整字符前缀，保留引号与数组的开销。", `
 return s`},
	{"ptcimage", "GroupOutput", "遇到图片就交付前面的文字，保持文字、图片和剩余文字的位置。", `
 return nil`},
	{"ptcstop", "KeepProgram", "区分作用域正常结束、额度拒绝和硬中断，决定能否沿用运行环境。", `
 return false`},
	{"ptcreplay", "ProgramHistory", "从两层调用的日志还原模型消息，禁止重放工具、脚本和堆内容。", `
 return nil`},
	{"flowinput", "WorkflowFields", "读一次工具参数，区分字段缺失、类型不对和可以继续检查的空字符串。", `
 return true`},
	{"flowmeta", "PlanTitle", "从已经通过格式检查的元数据中找出第一个没有名字的阶段。", `
 return 0`},
	{"flowreturn", "FinishPlan", "只有成功结束的工作流能交回结果，出错和取消都要丢弃半成品。", `
 return value`},
	{"flowclip", "PreviewJSON", "用 UTF-16 码元计预览长度，正文和省去的长度分开返回。", `
 return text, 0`},
	{"flowslots", "AgentSlots", "计算可以同时等待的子任务数，保留手动配置，自动值限制在一到十六之间。", `
 return cores`},
	{"flowquota", "MemberNumbers", "逐个审核子任务，拒绝的请求保留自己的位置，成功的成员单独连续编号。", `
 return nil`},
	{"flowlane", "AdvanceLane", "用就绪消息驱动一条流水线，第二件商品可以抢先进入下一步，输出仍按输入排列。", `
 return nil`},
	{"flowshape", "RequiredKeys", "在启动前验证要求的字段确实声明过，并坚持根节点是对象。", `
 return true`},
	{"flowunion", "SingleBranch", "一个价格只能命中一个分支，区分零次、一次和多次匹配。", `
 return len(matches)>0`},
	{"flowroute", "MemberModel", "在调用时选择子任务模型，并保持父会话与下一个兄弟的选择不变。", `
 return parent`},
	{"flowcommit", "AcceptReport", "区分程序内部暂存、外层失败和最终提交，拒绝第二次覆盖。", `
 return staged`},
	{"flowguard", "AllowedEffects", "把提交结果前后的工具调用分开，拦住提交后的副作用。", `
 return calls`},
	{"flowjob", "ClaimJob", "让命令和工作流共用同一份后台名额，按所有者分别计算。", `
 return true`},
	{"flowonce", "CollectReturn", "同一份结果只交付一次，区分提醒、随通知交付、第一次主动读取和重复读取。", `
 return result,result`},
	{"watchoffset", "SeenChunks", "按输出流的累计字节位置取回所需的整块，起点落在块内也不截开内容。", `
 return nil`},
	{"watchtail", "LostPrefix", "从总字节与实际留存内容算出最早可见位置，判断当前查看者有没有错过前缀。", `
 return 0,false`},
	{"watchbudget", "UnreadFloor", "计算结算时需要尽量留住的字节，让模型在第一次读取之前仍能拿到已保留的输出。", `
 return settled`},
	{"watchscope", "WatchVisible", "区分某个会话、共享作业和明确授予的全部视图。", `
 return true`},
	{"watchevent", "Unsubscribe", "按订阅编号精确移除一次监听，重复退出不影响仍在收看的订阅。", `
 return ids`},
	{"watchremove", "ForgetJob", "只有可见且已经结算的工作可以从观察表里移除，保留其他作业的先后次序。", `
 return ids`},
	{"storename", "DomainNameOK", "只接受以小写字母开头、后面仅有小写字母、数字或下划线的存储单元名。", `
 return name!=""`},
	{"storeowner", "ClaimDomain", "读取前先占名，读取失败撤销占用。重复申请不能再次执行加载。", `
 return load()==nil`},
	{"storecommit", "CommitPrice", "先写盘，写成功才替换内存价格并允许通知观察者。错误保留原价。", `
 return next,true`},
	{"storestamp", "AcceptStamp", "只接收当前版本和明确列出的旧版本。", `
 return stored<=current`},
	{"storeseed", "SeedFromLegacy", "分文件已有声明的目录或全局槽时，不再从旧整表补行。", `
 return compatible`},
	{"storebad", "RecordFate", "分开处理无法识别的外层、违反业务约束的记录和可用记录。", `
 return "use"`},
	{"storebatch", "PresentOnce", "只保留存在的键，按输入第一次出现的次序去重。", `
 return requested`},
	{"storeundo", "StageDelete", "第二次移动失败时尝试还原已经暂存的每项，区分回滚成功与状态未知。", `
 return "commit"`},
	{"storeclose", "DrainWrites", "关门后拒绝新写，已排队的继续。遇到状态未知时停止继续交给后端。", `
 return len(inputs)`},
	{"rowstamp", "HasCheckpointCell", "读懂版本、序号和是否写了值。区分空值与缺字段，序号最小为负一。", `
 return hasValue`},
	{"sameborn", "SameGeneration", "比较创建时刻、初始目录和是否继承，判断是否还指向原来的会话。", `
 return left.Created==right.Created`},
	{"publiccut", "VisibleCut", "只看对外提供读数且版本正确的行，找出这些结果共同覆盖的位置。", `
 return 0,false`},
	{"oldcaption", "AllowFormerTitle", "只从同一会话的旧格式取回标题。当前格式、未来格式和陌生会话都拒绝。", `
 return same`},
	{"overlap", "FirstLogRead", "求恢复时日志第一个要读的位置。任何缺失或版本过期都退到零，注册表为空则不读。", `
 return 0,true`},
	{"rowresume", "Reprice", "按行的进度继续累加。已读过的事件不能重算，覆盖不了的缺口必须报错。", `
 return saved,true`},
	{"poisonrow", "RepairPair", "价格或标题任一检查失败时，丢开两项缓存，从完整日志重建。", `
 return cache`},
	{"lastseed", "BranchCut", "从多代分支的事件中选出本代继承标记，忽略普通重开。", `
 return 0`},
	{"resumemark", "CreatedThrough", "日志恢复时先计入修复和必要的重开标记，再计算创建时可见的最后一条。", `
 return last`},
	{"retrybill", "AccountSettlement", "保留上一次结算。同一次尝试的修订只计差额，重试从另一笔开始。", `
 return total+current`},
	{"sectionstate", "SectionUpdate", "按段名更新提示，保持原位，支持撤下与整轮重建。", `
 return current`},
	{"cacheclock", "NextFlush", "首条未写事件启动定时器。计数、回合结束或时间先到者负责刷盘。", `
 return now+interval`},
	{"slotname", "PairName", "把作用域和条目名拆成两段，验证两侧均以小写字母起头，其余只能是小写字母、数字或连字符。", `
 return name!=""`},
	{"wirevalue", "HeaderReady", "去掉首尾空白后，只接受由可见 ASCII 组成的非空值。这里只检查合成输入。", `
 return text!=""`},
	{"payorder", "AuthOrder", "根据指定计费、路由偏好和调用者接受的方式决定尝试顺序，不读取任何值。", `
 return accepts`},
	{"targetsite", "SameSite", "仅当协议、主机、有效端口一致且没有用户信息时，允许指定部署的授权候选。", `
 return a.Host==b.Host`},
	{"authpick", "ResolveChoice", "未配置继续，解析失败或已配置但格式不合法则停止。只在最终选中的授权上组装请求头。", `
 return "missing"`},
	{"recordcopy", "CopyFields", "交出当前设置的独立副本，防止调用方改坏尚未提交的状态。", `
 return fields`},
	{"flowowner", "AcceptFlow", "同一记录键只允许一个流程，选取第一种或指定方法，同一键运行时拒绝第二个申请。", `
 return method`},
	{"authcommit", "CommitGate", "只允许活跃尝试开始提交。旧请求返回、主动取消或在途提交时分别决定下一步。", `
 return "提交"`},
	{"authproof", "ProveGrant", "确认本轮对应键确实发生了写入，结束时仍有记录，区分取消和失败。", `
 return "授权成功"`},
	{"shellnames", "PublicNames", "移除宿主另行指定的私密变量名，其余名称保持原顺序。", `
 return names`},
	{"serviceorigin", "HostService", "只接受 HTTPS 根地址。仅在显式启用时允许本地回环 HTTP。", `
 return raw!=""`},
	{"returnport", "ReplyPort", "从回环 HTTP 来源提取显式的非零端口，拒绝默认端口推断和其他主机。", `
 return 80`},
	{"fieldscope", "OverlayPairs", "合并两层选择，保留第一次出现的位置，让同名的后值覆盖前值。", `
 return base`},
	{"replylayers", "PlatformReply", "区分网络失败、登录过期、外层失败、业务失败和可用响应。", `
 return "ok"`},
	{"onebrowser", "LoginAction", "判断一次新的登录点击能否复用还在运行的尝试，结束态要开启下一次。", `
 return "new"`},
	{"smallerclock", "LoginWindow", "算出初始化结束后真正还能等待多少毫秒，两条时限取早的一条。", `
 return offered`},
	{"browserpath", "PageTarget", "先检查目标路径，再按显式开关把 HTTPS 页面定向回已选平台。", `
 return given`},
	{"callbackgate", "CallbackDecision", "区分格式无效、已经用过和可以领取三种回调，先验格式再查占用。", `
 return 0`},
	{"devicecycle", "DeviceStep", "区分首次创建设备记录、复用已有记录和拒绝损坏记录。", `
 return "create"`},
	{"profileonce", "ContactChoice", "按首选号码、备用号码、邮件的顺序选一个联系渠道，缺失时保持为空。", `
 return "none"`},
	{"exactwallet", "WalletText", "只接受两种币种和合法十进制文本，保留所有小数位和指数。", `
 return amount`},
	{"noticeroute", "NoticeAction", "逐项验证通知动作，只允许关闭或前往账号页。", `
 return true`},
	{"grantturn", "RejectGeneration", "用请求发出时的代数判断一条拒绝是否还能移除当前授权。", `
 return true`},
	{"watchpriority", "PendingRefresh", "合并状态刷新，凭据变化优先。只在宿主要求时纳入身份变化。", `
 return incoming`},
	{"revokebackoff", "LogoutSchedule", "从第一次立即请求开始，计算下一次重试前的等待，达到上限就停。", `
 return 0`},
	{"hostsession", "HostDelivery", "只允许当前授权对应的宿主向原地址发送请求，拒绝改写主机的请求。", `
 return true`},
	{"listingpath", "DirectoryURL", "从推理地址取回协议和主机，保留端口，换成根路径下的模型目录。", `
 return base+"/models"`},
	{"firstrow", "FirstModels", "按收到的顺序保留首次出现的非空模型名，数出跳过的行。", `
 return ids,0`},
	{"modelinputs", "UsableInputs", "理解输入和输出的差异，过滤未知输入并检查是否能出文字。", `
 return inputs`},
	{"clientgate", "ClientGate", "根据最低版本和内建模型集合分别返回准入、升级或不支持。", `
 return "允许"`},
	{"modellabel", "SafeBadge", "以用户可见的字素簇计长，阻止方向控制字符污染界面。", `
 return raw`},
	{"modellayer", "ApplyListing", "为目录中的输出上限封顶，撤销切回纯文本后遗留的图片预算。", `
 return remote,oldPixels`},
	{"modeloverride", "TryWindow", "将一组覆盖整体试用，失败时恢复原值并报告问题。", `
 return window,true`},
	{"offered", "ModelUse", "把可选、仅可恢复、显式拒绝和未知模型直通四种情况分开。", `
 return "可选"`},
	{"listscope", "ReuseListing", "按目录地址与授权代次判断是否允许复用旧目录。", `
 return before==after`},
	{"listwait", "ListingAction", "区分无授权、首次等待、复用新结果和先返回旧结果四条路径。", `
 return "立即返回"`},
	{"latecatalog", "CommitListing", "拒绝晚到的旧结果，失败时保留上一份可用目录。", `
 return incoming`},
	{"accountoptions", "ReadTiming", "分别检查网络等待时间和缓存寿命，明确两个零的含义。", `
 return true`},
	{"accountsend", "AdmitCall", "为每次调用重新核对登录、拒绝表和请求目的地。", `
 return "发送"`},
	{"modelpicker", "PickerRows", "只把已登录账号的可选模型交给选择器，补齐显示名称和默认生成上限。", `
 return nil`},
	{"fileowner", "ShareUpload", "只有部署、认证方式、授权代次与图片版本一致才复用上传结果。", `
 return old.Variant==next.Variant`},
	{"toolroute", "ToolProjection", "按模型支持的更新方式回放加入、移除和重新加入。", `
 return changes`},
	{"accountfailure", "AccountResult", "区分已退出、超额、凭据失效和普通错误，决定是否撤销授权。", `
 return code,false`},
	{"signouttask", "CancelMember", "只结束正在使用账号路线的任务，保留其收件箱。", `
 return running,0`},
	{"catalogentry", "CatalogInputs", "把缺省输入补成文本，区分空列表，拒绝未知类型和重复能力。", `
 return values,true`},
	{"replacecatalog", "CatalogChoice", "只有省略目录才采用内建顺序，显式空表继续为空。", `
 return defaults`},
	{"followlisting", "FollowCatalog", "核对协议、主机、端口和模型顺序，再决定是否读取官方目录。", `
 return true`},
	{"absentkey", "KeyDecision", "区分没有提供、格式不对和可用三种状态，只返回判断结果。", `
 return "ready"`},
	{"catalogoffer", "OfferIDs", "先按是否有授权决定能否展示，再区分目录失败与成功返回空表。", `
 return local`},
	{"modellimit", "OutputCap", "按显式请求、模型、路由的优先顺序选出上限，并标记是否来自默认值。", `
 return route,true`},
	{"disabledroute", "ThinkingChoice", "处理关闭推理的路线。显式冲突要报错，省略时使用路线默认值。", `
 return picked,true`},
	{"catalogwindow", "WindowAndUpdate", "先确定窗口，再按当前模型决定系统指令可否留在历史中，清除旧字段。", `
 return route,true`},
	{"defaultmarker", "EffortAfterResume", "从日志恢复选择，保留明确指定的强度，让旧默认值跟随新配置变化。", `
 return old`},
	{"patchorder", "ApplySettings", "依次合成每一层的整份配置，区分缺少配置、空配置和新对象。", `
 return base`},
	{"editaddress", "EditAddresses", "把缺少名字或重名的插件从可修改名单中去掉，保持原顺序。", `
 return ids`},
	{"inherited", "InheritedPrice", "去掉目标行自己的覆盖，保留插入时写入的初始值和别人的覆盖。", `
 return current`},
	{"literalpatch", "ReadSetting", "区分普通文本、符号表达式与不支持的标签，全程只读数据。", `
 return text, false, true`},
	{"resetpatch", "ClearOverride", "清空该插件的所有本地覆盖，保留禁用标记和独立插入。", `
 return rows`},
	{"ownentry", "RemoveOwned", "只删除本层插入的插件，同时收回它留下的修改。", `
 return rows,true`},
	{"lockowner", "ExpiredOwner", "验证锁记录的格式与存活证据，避免靠时间猜测锁是否过期。", `
 return true`},
	{"lockrelease", "ReleaseTicket", "为清理动作保留一次性状态，保护同进程下一位写者。", `
 return remove`},
	{"patchguard", "CheckedEdit", "在新读出的配置上计算修改，保存前复查目标和生效结果。", `
 return proposed,true`},
	{"reactivate", "PublishChange", "写入后验证启用结果，恢复失败或文件又变时保留证据。", `
 return next,next,"成功"`},
	{"savedefault", "CopySelection", "只取模型选择的公开字段，去掉上次的可选强度和目录元数据。", `
 return next,true`},
	{"saveticket", "QueueSave", "依提交顺序排队，前一项失败后仍让后一项执行。", `
 return nil,false`},
	{"picker", "PickerGroups", "仅展示非空目录，将不可用的提供方单独报告，保留注册顺序。", `
 return order,nil`},
	{"loginmodel", "LoginSelection", "根据凭据是否已配置、账户模型是否仍在目录里，决定要不要更新默认值。", `
 return saved,"保留"`},
	{"choiceroute", "ValidateChoice", "同时校验提供方、完整模型名和可选推理强度。", `
 return true`},
	{"nextadapter", "StepChoice", "在途请求固定使用同一个模型，下一步再接纳最近一次选择。", `
 return chosen,""`},
	{"choicereplay", "ReopenChoice", "按会话恢复等待使用的选择，给真正的新会话读取最新默认值。", `
 return fallback`},
	{"answerroute", "SummaryProvider", "依次尝试最近回答、最近请求头与可用的后备模型，给压缩历史的请求定位来源。", `
 return fallback`},
	{"livefields", "EditableFields", "沿对象向下，保留可在线编辑的字段和它们的祖先。", `
 return nil`},
	{"formlayers", "FormLayers", "把继承值、当前生效值和用户实际写过的字段分开放。", `
 return 0,0,false`},
	{"formdefaults", "PublicDefaults", "清除只写字段的默认值和必填标记，保留普通字段的默认值。", `
 return input`},
	{"secretslots", "SecretSlots", "用有序路径与布尔状态合并分支里的重复位置，区分未填与空值。", `
 return nil`},
	{"formmerge", "MergeSetting", "用同一份改动比较更新、替换和空对象的效果。", `
 return current`},
	{"slotindex", "SlotIndex", "根据规范十进制下标、操作和剩余路径判断能否追加。", `
 return -1,false`},
	{"resetfield", "ResetField", "对象取消覆盖时恢复继承值，数组删除时让后项前移。", `
 return current`},
	{"coldfields", "KeepOrdinary", "移走旧的在线值，保留同层的普通配置，再应用新表单。", `
 return raw`},
	{"formcheck", "CheckSetting", "先验证一组操作的最终候选，任一字段无效时拒绝整批。", `
 return before,false`},
	{"autopage", "PagePolicy", "把页面注册的所有者与配置版本分开，旧释放函数不能移除新页面。", `
 return current`},
	{"formversion", "FormVersion", "比较原始状态、实例和页面策略，区分配置变化、移除与重现。", `
 return old,false`},
	{"staleform", "SaveForm", "把版本检查移进写锁，遇到磁盘冲突时保留外部改动。", `
 return cached,false`},
	{"legacyform", "LegacySection", "按平台把旧设置节映射到新插件，只尝试导入一次。", `
 return key`},
	{"formremote", "FormReply", "区分请求无效、版本冲突、字段拒绝和保存成功。", `
 return "拒绝"`},
	{"presetshape", "BrokenPresetRow", "沿插件组进入第一条缺少名称的行，报告从一开始的行号。", `
 return ""`},
	{"presetstate", "PresetEnabled", "把父级关闭、条件待定和子级开关折叠成一个状态。", `
 return "开"`},
	{"presetlabel", "PresetLabel", "区分内置预设的本地化名称、自定义标题和原始编号。", `
 return id`},
	{"presetorder", "PresetBefore", "在优先级相同或缺失时用稳定的编号区分条目。", `
 return false`},
	{"presetchoice", "ResolvePresetID", "按显式选择、个人默认、部署默认解析预设，区分未指定和找不到。", `
 return "未指定"`},
	{"presetservice", "AddService", "逐项检查服务的隔离声明和重名冲突，再挂入作用域。", `
 return false`},
	{"presetready", "MountPasses", "沿依赖关系逐轮启动，识别没有进展的一轮。", `
 return nil,false`},
	{"presetlease", "PinPreset", "只为可用版本增加引用，区分缺失和故障。", `
 return refs,false`},
	{"presetretire", "CollectPreset", "检查退役标志、引用数和注册表归属，保证清理只发生一次。", `
 return false`},
	{"presetchild", "InheritPreset", "子代理复用父代理的版本，独立创建才找最新版。", `
 return latest`},
	{"presetevent", "FoldPreset", "从会话头开始按事件顺序折叠最后一次选择。", `
 return header`},
	{"presetswitch", "CanSwitchPreset", "在回合开始前按版本和已记录名称判断是否重选。", `
 return "拒绝"`},
	{"presetview", "PublicPresetRow", "按白名单拷贝展示字段，进入分组但不带出插件参数。", `
 return nil`},
	{"presettools", "NarrowPresetTools", "按宿主顺序取可用工具和预设工具的交集。", `
 return nil`},
	{"presetprompt", "PresetDelegates", "按实际开放的两种委派工具重建给模型的说明。", `
 return ""`},
	{"presetresume", "RecoverPreset", "重开时优先回放选项，避免用新默认覆盖旧会话。", `
 return fallback,nil`},
	{"pluginmention", "MentionSpan", "按 UTF-16 计算合法插件链接的起点和开区间终点。", `
 return 0,0`},
	{"pluginrefs", "FirstMentions", "只保留用户正文首次提及的插件包，保留原顺序。", `
 return nil`},
	{"pluginrecall", "RecallBudget", "分别限制引用数量和单包行数，另报总数。", `
 return 0,0,0`},
	{"pluginaddress", "PackageRequest", "区分作用域开头的符号和版本分隔符。", `
 return "","",false`},
	{"pluginorigin", "PinnedSource", "比较已固定仓库的来源时保留子目录，剔除提交差异。", `
 return ""`},
	{"plugindep", "SavedDependency", "用配置目录还原本地依赖，保留安装别名。", `
 return ""`},
	{"registryurl", "RegistryBase", "验证仓库地址，统一路径结尾并保留镜像子目录。", `
 return ""`},
	{"registryplan", "RegistryFallback", "只有已知公开来源才可以在镜像间重试。", `
 return nil`},
	{"installfault", "PackageFault", "结合超时、命令缺失和明确的诊断确定主要故障。", `
 return "unknown"`},
	{"registryblame", "MirrorRetry", "仅在可重试故障来自软件源时改用下一项。", `
 return false`},
	{"nextrelease", "SortCandidates", "把候选版本按语义版本倒序，舍弃无效值和非升级项。", `
 return nil`},
	{"updateorigin", "Replaceable", "要求现有版本能被重新安装，拒绝来源不明的替换。", `
 return false`},
	{"officialtarget", "BundleLocation", "区分发行安装和源码工作区，要求源码候选唯一且就绪。", `
 return ""`},
	{"blockedbuild", "BuildNames", "只提取具体的被阻止构建项，排除通配符。", `
 return nil`},
	{"pendingbuild", "MergeBuildQueue", "合并新的待决定项，不覆盖先前已确认的决定。", `
 return nil`},
	{"builddecision", "ApprovePending", "先核对整批申请，再原子地更新仍在等待的决定。", `
 return nil,false`},
	{"bundlecatalog", "CatalogOrder", "合并已选、已装和随宿主提供的包名，保留首次出现顺序。", `
 return nil`},
	{"bundlerows", "ForeignRows", "先收集自己插入的行，再找出只改过的其他行。", `
 return nil`},
	{"patchaddress", "PatchPermission", "证明一个运行实例唯一对应一行可修改的配置。", `
 return "只读"`},
	{"togglepatch", "SwitchAction", "试算去掉覆盖后能否恢复默认值，保留其他字段。", `
 return "保持"`},
	{"hostplatform", "HostSupports", "在允许的平台列表里识别 Linux 下的 WSL 环境。", `
 return false`},
	{"releasewindow", "InVersionWindow", "用半开区间解释预发布版本比较。", `
 return false`},
	{"pluginengine", "RuntimeRules", "按显式引擎优先级选出要检查的依赖范围。", `
 return nil`},
	{"exactpair", "VersionPair", "把作用域包和插件版本拆开，要求运行时也有精确版本。", `
 return "","",false`},
	{"policyhealth", "RecordHealth", "保留能读的记录，只要有坏项就拒绝自动覆盖整份文件。", `
 return 0,false`},
	{"grantversion", "AdjustGrant", "新增授权须确认风险并匹配当前版本，撤销旧授权单独处理。", `
 return nil,false`},
	{"selectbundle", "ChooseBundle", "启用前确认包可加载，停用时允许移除已损坏的选择。", `
 return nil,false`},
	{"applychange", "ApplyReceipt", "分别报告文件变化、运行状态和重启原因。", `
 return false,""`},
	{"stopprofile", "CanUninstall", "根据启动记录、当前实例和管理权判断能否移除依赖。", `
 return false`},
	{"operationname", "ReportedPackage", "诊断只展示能确认的包名，路径和无效输入保留为空。", `
 return ""`},
	{"pluginrequest", "AllowPluginCall", "检查宿主是否启用插件入口，区分没有传开关与明确关闭。", `
 return "拒绝"`},
	{"pluginround", "FreshReferences", "只从第一次出现的新用户输入选出引用，重放时保留旧摘要。", `
 return nil`},
	{"lookupanswer", "LastAnswer", "从一次查询返回的多项结果中取最后一项，空结果单独处理。", `
 return "",false`},
	{"versionqueue", "DetailSlots", "限制查询的版本数，并把结果放回原来的序号。", `
 return nil,0`},
	{"outputtail", "LogSuffix", "跨多次输出保留最后一段字节，并记住是否发生过截断。", `
 return nil,false`},
	{"runrecord", "GuardRun", "区分无记录、无效记录、进程仍在和进程已结束。", `
 return "拒绝"`},
	{"lockbackup", "RestoreAction", "恢复之前存在的文件，同时移除本次才生成的锁文件。", `
 return "忽略"`},
	{"installedid", "ChangedDependency", "从安装前后的直接依赖中找出唯一发生变化的包。", `
 return ""`},
	{"confirmrelease", "ExpectedRelease", "检查实际包名与版本相符，并核对是否声明了插件功能。", `
 return "拒绝"`},
	{"treefix", "RepairOption", "根据原先是否有锁文件决定如何重建依赖目录。", `
 return ""`},
	{"commitpoint", "StartApplying", "在接受取消和进入应用之间只允许一种结果胜出。", `
 return false`},
	{"cancelreceipt", "StopInstall", "判断当前能否取消，区分请求停止与已经完成清理。", `
 return "未知"`},
	{"restoreversion", "UpgradeSequence", "写出有无热更新时升级失败后的恢复顺序。", `
 return nil`},
	{"packagecounter", "InstallOutcome", "先确认包已安装，再独立判断有没有启用和能否立即生效。", `
 return "未开始"`},
	{"checkaccess", "ManageAccess", "让每个管理请求单独获得授权，区分拒绝、取消和无人回答。", `
 return "ask"`},
	{"pluginpage", "InventoryCut", "计算一页的左右边界和下一页起点，区分越界和不合法输入。", `
 return 0,0,0,false`},
	{"toolview", "VisiblePluginKeys", "在原始清单与给模型的条目之间分开选择字段。", `
 return nil`},
	{"twoerrors", "ManagementReply", "按是否通过参数校验区分工具错误与结构化的管理失败。", `
 return ""`},
	{"nextaction", "ManagerAdvice", "以应用状态为准，给失败选择具体修复方式，确认何时需要重启。", `
 return ""`},
	{"storedesk", "PluginCounter", "分开保存包选择、行覆盖和进程实例，重启时才重算生效状态。", `
 return false,false,false`},
	{"stocklive", "LiveTransition", "先判断配置开关，再比较正在运行的版本，按顺序交还旧资源并启动新实例。", `
 return nil`},
	{"filemark", "ModuleStale", "区分文件消失、首次遇到的文件、已经有记录的文件，按观测精度选择比较规则。", `
 return false`},
	{"keepsample", "RememberSample", "先保留待重启的旧值，再采用比较时的值，最后处理本轮新发现的文件。", `
 return ""`},
	{"watchroot", "WatchTarget", "沿父目录寻找可用根，保留还没建好的相对路径，拒绝用普通文件作父目录。", `
 return "",false`},
	{"onechange", "DirtyPasses", "把刷新期间的连续通知合为一次补跑，并在关闭后停止消费。", `
 return 0`},
	{"reloadqueue", "ReloadTurns", "按入队顺序处理刷新，跳过嵌套请求和已取消请求，让后继能在前项失败后继续。", `
 return nil`},
	{"importwalk", "ImpactedModules", "由改动文件沿反向引用边寻找全部使用者，遇到环只访问一次。", `
 return nil`},
	{"fiberowner", "ManagedAncestor", "顺着实例的父指针寻找同批受影响且受配置管理的祖先，防止父链成环。", `
 return ""`},
	{"holdmodule", "ReplacementReason", "先保护宿主，再检查实例归属，留下可单独更新的文件。", `
 return ""`},
	{"updatecycle", "LinkedCycle", "从改动入口读出依赖，找出能回到本轮入口的文件并避开外部依赖。", `
 return nil`},
	{"manifestwalk", "NearbyManifests", "从源文件父目录往上查包清单，抵达解析根就停止。", `
 return nil`},
	{"mappedmove", "MovedBundle", "按保留的包名核对真实目录，让移除、原地升级和换位置得到不同结果。", `
 return false`},
	{"profilestamp", "RefreshDecisions", "比较整包选择和补丁，成功才记住本轮输入，手动刷新仍可重试。", `
 return nil`},
	{"preparesource", "StageFactories", "先按实例顺序加载需要替换的实现，一份模块只加载一次，失败时保留全部旧实例。", `
 return nil,false`},
	{"swapattempt", "AttemptSwaps", "在每次停止之前记录旧实例，启动失败就把已经停掉的范围交给恢复过程。", `
 return nil,nil`},
	{"recoverbatch", "RestoreBatch", "撤下已经上线的新实现，按停止顺序恢复旧实现，某个恢复失败也要继续。", `
 return nil`},
	{"oneshot", "RunWords", "识别单次执行的三种入口，保留交给任务解析器的原始词序。", `
 return nil,false`},
	{"jsonflag", "WantsJSON", "任务解析失败前先判定错误该走哪个通道，跳过参数值和裸文本。", `
 return false`},
	{"taskwords", "TaskWords", "把参数区与正文分开，用一个空格拼词，拒绝把管道占位符夹在任务里。", `
 return "",false`},
	{"taskpipe", "InputTask", "该读管道时保留原始换行，已有正文时切勿继续读取。", `
 return "",false`},
	{"policytext", "PolicyPreview", "把沙箱边界与审批选择独立地画成提示，重复选择同一目录只保留一次。", `
 return ""`},
	{"freshcontext", "NeedReminder", "目录、权限或身份发生变化时才发送新的运行时上下文。", `
 return false`},
	{"grantroot", "GrantedFile", "用路径分段匹配显式授权目录，拒绝相似前缀和跨目录跳转。", `
 return "",false`},
	{"adopt", "AdoptRun", "在接管会话前拦下缺失目录、不同目录、子会话和无法组成的预设。", `
 return ""`},
	{"runwindow", "RunWindow", "只保留本次任务起点之后、属于根会话且从新回合开始的事件。", `
 return nil`},
	{"livedelta", "LiveNote", "把连续进度片段即时写到诊断通道，只开一次头，只补必要的换行。", `
 return ""`},
	{"callinput", "ToolArgument", "空参数映射成对象，无效或数值溢出的 JSON 保留原始文本。", `
 return nil`},
	{"answertext", "VisibleAnswer", "跳过非文本块，用本轮最后一条有可见文字的消息更新最终回答。", `
 return ""`},
	{"retrytotal", "AttemptTotal", "每一次尝试只取末次用量，缺任意一次就不公布本步合计。", `
 return 0,false`},
	{"utf8budget", "TrimPreview", "按字节限制进度文本，不能留下不完整的 UTF-8 字符。", `
 return "",false`},
	{"boundtree", "PreviewTree", "递归查看字符串、数组和对象的键值，遇到过深容器就停止。", `
 return nil`},
	{"linebudget", "LineBudget", "把换行算进整行预算，依次尝试完整行、顶层标量行和类型行。", `
 return ""`},
	{"runexit", "RunExit", "把可见答案和进程退出码分开，达到长度上限时仍保留部分答案。", `
 return "",0`},
	{"startupfail", "StartupFailure", "将错误阶段映射到标准输出、标准错误和退出码，避免将用户输入写入诊断。", `
 return ""`},
	{"argprefix", "ArgumentPrefix", "在第一个应用词前消费补丁，每个 --patch 只拿一个值，其余参数原样保留。", `
 return nil,words,true`},
	{"dumpchoice", "ChooseDump", "区分重复同一选项和多个不同选项，检查应用参数与仅默认层导出的冲突。", `
 return "",true`},
	{"profileleaf", "ProfileLeaf", "先拒绝路径分隔符、保留名和控制字符，再拼接配置根目录。", `
 return name!=""`},
	{"bundleorder", "MigrateBundles", "比较有序列表和配置名，精确迁移旧模板，过滤退役包时不改变其他顺序。", `
 return selected`},
	{"swapback", "FinishSwap", "发布失败后检查目标是否空缺。有旧目录才恢复，同时保留恢复错误。", `
 return publish`},
	{"layerread", "ReadLayerFile", "仅跳过可选文件的缺席，拒绝非法编码、符号链接和超限输入。", `
 return nil,false,nil`},
	{"layerstack", "StackPrice", "按包、配置、全局、命令行的顺序观察价格，区分缺失、零值与重复覆盖。", `
 return []int{base}`},
	{"pluginurl", "PluginURL", "只有新插入的相对或绝对文件名需要变成文件 URL，身份断言保持原文。", `
 return name`},
	{"changeset", "TracePrice", "按层末快照记录真实变化，区分同层撤销和跨层改回原值。", `
 return initial,nil`},
	{"originruns", "SourceRuns", "只合并相邻的同来源行，分组输出时保持符号表达式与输入次序。", `
 return nil`},
	{"pathdefault", "SchemaDefault", "只解析受信任声明中精确匹配的单字段标记，保留普通对象和未知文字。", `
 return "",false`},
	{"filestack", "WalkFiles", "用当前递归路径识别循环，离开分支后允许重复引用，子项不覆盖根目标。", `
 return nil,true`},
	{"configref", "ConfigRefs", "按首次出现的次序复用声明，区分没有声明、受限投影和未知插件。", `
 return nil,true`},
	{"dormant", "NeedsConfig", "先判断是否强制成组，再检查停用状态和必填声明，分清缺席与非法值。", `
 return required`},
	{"patchscope", "PatchReference", "按最后一个 ID 找目标，再判断名称和插入操作是否允许套用该目标规则。", `
 return ""`},
	{"schemaexit", "WriteSchemaStatus", "分开写文档与诊断，文档不完整或写入失败时返回非零退出码。", `
 return 0`},
	{"plugintail", "PluginTail", "只解析管理入口的配置选择器，遇到第一个转交词就停止。", `
 return "",words,false`},
	{"versionargs", "ReadVersionArgs", "把包名、运行时版本和同意风险分开读取，拒绝重复项和缺值。", `
 return VersionArgs{},false`},
	{"manageinit", "ManagementPlan", "在持锁后只初始化缺失的清单，不改已有补丁或运行时根文件。", `
 return nil,false`},
	{"versionreply", "ApprovalAction", "只放行当前精确版本，在规则落盘后确认成功，允许撤销历史授权。", `
 return "allowed",true`},
	{"localarg", "AnchorLocal", "切换进配置目录之前，只把明确的相对安装路径锚定到调用目录。", `
 return arg`},
	{"installspecs", "InstallWords", "只提取显式安装目标，保留原顺序和原始参数，不把查询当成安装。", `
 return argv`},
	{"precheck", "FirstDenial", "仅在有证据的未豁免冲突处提前停止，离线仍检查本地目录。", `
 return "",false`},
	{"livetail", "ObserveProcess", "原样转交当前分片，分流和合流按字节留尾，共用输出端时串行写入。", `
 return chunk,nil`},
	{"hostlookup", "HostSources", "按安装树查找第一个有清单的候选，不能越出安装范围或跳过同名普通包。", `
 return "",false`},
	{"layerselect", "PlanBundles", "保留已有选择顺序，删除消失的依赖，仅按次序补入新增的插件包。", `
 return selected`},
	{"activateall", "CommitSelection", "新包全部通过平台与补丁校验后才一次保存，检查失败时保留依赖。", `
 return true,save(next)`},
	{"installend", "FinishPluginRun", "区分子进程失败、安装后拒绝、修复失败、平台拒绝与成功，按阶段执行恢复。", `
 return exit,"child"`},
	{"appshape", "LaunchTarget", "保留内置包的相对次序，区分可运行的宿主、外部配置和不支持的组合。", `
 return ""`},
	{"wholelayer", "ReadyLayers", "每个包使用独立的暂存区，所有补丁都成功后才交付这一层，失败可继续下一个包。", `
 return nil,nil`},
	{"bootdata", "SnapshotTool", "区分纯数据修改和结构修改，按字段检查类型并保留本次已接受的值。", `
 return nil,false`},
	{"slotdelta", "SlotDelta", "分别组合内置层和完整层。比较最终值，保留目标未出现、名称不符以及后层覆盖的语义。", `
 return "","",false`},
	{"fixedhome", "StoreCodec", "识别两个存储目标的固定目录引用，只把明确允许的编码传给运行时。", `
 return "",false`},
	{"flagrow", "FoldSwitch", "逐项处理 disabled 和 config。缺席保留旧值，显式 false 恢复启用，新配置整体替换。", `
 return "",false`},
	{"mountedfiles", "FileOffer", "区分模板保留、显式空配置和禁用，按工具插件自身的默认开关判断可见能力。", `
 return nil`},
	{"missingwrite", "CallOffered", "让可见目录和实际分发表同时缩小，检查未知调用没有副作用，并保留原来的注册表。", `
 return "",false`},
	{"listingid", "PinListing", "把一次发布当成不可变对象，保留旧引用，同时识别掉线和按需加载的作用域。", `
 return func() bool { return false }`},
	{"loadmemory", "KeepLoaded", "收到完整目录后逐个检查每个会话已加载的名字。断开连接时保留选择，真正下架才忘记。", `
 return nil`},
	{"liveclass", "ClassifyOffer", "并行只接受明确的肯定答复。旧定义的分类器不应执行，分类失败时保留独占调度。", `
 return ""`},
	{"secondlook", "CheckTwice", "记录准备时是否捕获定义，允许策略拒绝未知名字，在真正调用之前再次核对身份。", `
 return ""`},
	{"inflight", "FinishLabel", "执行已开始时保留原调用的返回值和结果解释规则。目录变化本身不能触发补发。", `
 return "", false`},
	{"rootpath", "RootPath", "先判断能否从根目录直接调用，再区分只能在程序内部使用的绑定和完全未知的名字。", `
 return ""`},
	{"errorticket", "UnknownReceipt", "分开核对 SDK 的错误类与错误码，以及回到模型的调用标识、错误位和可直接调用的名称。", `
 return ToolReceipt{}`},
	{"acphello", "EditorHello", "协议只支持一个版本。把附件服务与当前模型能否收图分开判断，查不到时保留文本通道。", `
 return EditorReply{}`},
	{"acpdir", "MatchCounter", "两侧都能解析才比较真实路径，任一边缺失时成对退回清理后的原路径。", `
 return false`},
	{"acpkey", "ReadDeskKey", "严格解码二元数组，校验时间的安全整数范围与标识，再重新编码比对原文。", `
 return DeskKey{}, false`},
	{"acppage", "DeskPage", "先按时间降序、同刻编号升序排序。跳过不可恢复项和游标之前的位置，用额外一条合格记录判断还有下一页。", `
 return nil, nil`},
	{"acpblocks", "JoinDeskInput", "链接转为有明确边界的文字。图片处先冲刷文本，任一块失败就丢弃本批的中间结果。", `
 return nil, false`},
	{"acpchoice", "PickDeskModel", "用完整的提供商和模型二元值查候选，失败保留旧值，成功切换时让新模型选择默认档位。", `
 return current, false`},
	{"acpmount", "DeskMounts", "先验证整张清单的名字和传输方式，全部成功后才允许挂载。目录只交给本地子进程。", `
 return nil, false`},
	{"acpreply", "AnswerOnce", "请求编号用于路由，工具编号用于关联。只消费一次，严格承认 allow-once，未知或过期答复不产生授权。", `
 return "", ""`},
	{"acpfeed", "DeskUpdates", "先过滤事件归属，按内容块发送，助手用量跟在这一条消息后面。工具开始和结束用同一个调用标识。", `
 return nil`},
	{"acpdrain", "ReleaseDesk", "取消只通知工作线程停下。先在锁内取得当前任务，再离开锁等待它完成，最后释放会话。", `
 return nil`},
	{"appsection", "SelectGuides", "按负责注册说明的组件筛选。依赖服务缺失时也撤下说明，保留其他组件和共享源表。", `
 return nil`},
	{"appskills", "MenuSkills", "先按技能的提供方区分，再检查共享卡片开关。停用一个提供方不能改变另两类来源。", `
 return nil`},
	{"apptime", "WatchDeskClock", "分开记最近消息、跨轮最近时间提示和本轮提示。开始新回合时只清除本轮的部分。", `
 return DeskClock{}`},
	{"appzone", "ChooseDeskZone", "先算是否到刷新边界，时钟倒退也重新采样。合并去重两个时区来源，只有唯一报告可直接解释当地时间。", `
 return "",false,false`},
	{"appschema", "ListDeskRows", "列出状态但不抄运行值。先按包名过滤再分页，精确查询用完整条目标识。", `
 return nil, 0`},
	{"apptypes", "TypeShelf", "从接口签名出发，发现新类型时先标记再继续展开，最后按原目录顺序输出。", `
 return nil`},
	{"appinspect", "InspectDesk", "顺序检查提供方、方法、参数形状和目标。保留能让调用者决定下一步的错误类别。", `
 return ""`},
	{"apppresent", "PresentDesk", "逐项核对输入，原路径不能是链接。整批验证成功且调用未取消后才形成待发布结果。", `
 return false`},
}
