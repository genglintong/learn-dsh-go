# 运行时契约

`run <prompt>` 成功时向 stdout 写一行 `{"text":"…","events":[…]}`。失败时 stdout 为空，stderr 只写稳定错误码，退出码为 1。用法错误为 2。事件在每个回合从 1 开始递增，`round` 是从 1 开始的模型请求序号。工具异常写进 `tool.result` 的 `code` 并作为工具文本回填，模型仍有机会给出答复。

| 事件 | 字段 |
| --- | --- |
| `turn.started` | `seq,type` |
| `model.request` | `seq,type,round` |
| `tool.request` | `seq,type,round,tool,callId` |
| `tool.result` | 上一行字段，加 `text`，失败时再加 `code` |
| `turn.completed` | `seq,type` |

消息使用 `user`、`assistant`、`tool` 三种角色。助手可以同时携带文本和工具调用。先追加一条带完整调用列表的助手消息，再按工具调用次序追加结果消息。请求中仅主动暴露当前 profile 的 schema，执行工具前还会重新检查权限。`DSH_MAX_ROUNDS` 接受十进制整数 1–20，默认 4。最后一轮仍请求工具时返回 `round_limit`，该批工具不执行。

`DSH_EXTENSIONS=catalog-label` 结构化地启用示例插件。扩展在启动时注册，重复工具名返回 `duplicate_tool`，未知扩展返回 `invalid_config`。profile 同样约束扩展工具。

用 `DSH_STORE` 选择本地目录，默认 session 为 `demo`，`DSH_SESSION` 可覆盖。session ID 为 1–64 个 ASCII 字母、数字、下划线或连字符。每个完成的 turn 产生一个版本固定为 1 的不可变 JSON 文件，包含新增消息和事件，文件名为八位 revision。`replay <session>` 读取这组记录。运行时加载连续 revision，失败回合保持原 journal，提交竞争返回 `session_conflict`。文件内容会同步后原子提交，部署模型是本地文件系统，断电时目录元数据的持久性由文件系统决定。使用合成 prompt。回放文件包含完整课程消息。

`DSH_PROVIDER=deepseek` 使用 Bearer 鉴权、`DSH_MODEL` 指定模型并禁用 thinking。它发送 `stream: true`，读取 SSE 的 `choices[0].delta`（choice index 0）直至 `[DONE]`。SSE 按 UTF-8 字节限制行长度，工具增量字段使用数组。从同一个 tool index 合并函数名、参数片段等字段，再按 index 排序。HTTP 失败返回 `provider_http`，无法读取或识别完整流返回 `provider_stream`，传输错误返回 `provider_transport`。若未选择 provider，使用 `scripted`。

`rpc` 使用 LF 或 CRLF 分帧的 UTF-8 JSON-RPC 2.0，可调用 `run({prompt, session?})`、`replay({session})`、`shutdown()`。服务器按 stdin 顺序处理，一次只驱动一个 turn，stdout 每行一个响应。省略 `id` 的合法通知执行但不响应。支持字符串、安全整数及 null 请求 ID，课程接口使用单条请求帧，每帧 UTF-8 文本最多 1 MiB。解析、请求结构、未知方法和参数错误分别用 `-32700`、`-32600`、`-32601`、`-32602`。运行错误用 `-32000`，消息为相应 CLI 错误码。

## 通用 Chat Completions 路由

`DSH_PROVIDER=chat-completions` 使用和 `deepseek` 相同的流式解析、参数和工具回填。必须提供 `DSH_BASE_URL`、`DSH_MODEL`、`DEEPSEEK_API_KEY`。地址为 API 根路径，客户端在末尾拼接 `/chat/completions`，不自动补 `/v1`。默认使用 HTTPS，本机回环可以用 HTTP。不跟随重定向，错误输出不得带响应正文或请求头。这个选项不发送厂商专用的 `thinking` 字段。`deepseek` 保持原有默认地址和请求约定。两种设置都与 SDK 的 Messages 路径分开。

## 内存工作区

基础 CLI 通过 `DSH_EXTENSIONS=workbench` 在一次 `run` 内共享一个工作区。每次运行从带加法错误的 `price.go` 开始，结束后丢弃。普通 RPC 与 SDK 入口拒绝这项扩展。`status-only` 也会拦截工作区工具。Go 练习可以在自己的注册表中只装配部分工具，再加逐次审批。

- `file_path` 是平面文件名，符合 `^[A-Za-z0-9_][A-Za-z0-9_.-]{0,79}$`。最多 32 个文件，含初始文件。单文件上限 64 KiB，未知字段拒绝。不会映射到操作者的工作目录。
- `read` 带可选正整数 `offset` 和 `limit`，从 1 号行开始，默认最多读 2000 行。返回带行号的文本视图。偏移超界与文件不存在分开报告。
- `write` 接收 `content`，在写入前按 UTF-8 字节检查长度，将 CRLF 规范为 LF，允许新建或覆盖。`edit` 使用非空 `old_string` 和不同的 `new_string`，按规范化后的字面文本替换。无匹配返回 `no_match`，多次匹配须明确 `replace_all: true`。超限返回 `file_too_large`，失败保留原文。
- `fix total` 是脚本模型的合成任务。依次读、改、读回，再回答。CLI 的 `verified` 只表示看到了新表达式。独立验收程序 [cmd/repair](../go/cmd/repair/main.go) 限制可编译的源码并执行真正的 Go 测试。

## SDK 项目文件工具

[第 26–32 章](../book/26-page.md)操作 SDK 会话的当前目录。前节的内存工作区仍用于脚本 CLI、编辑入门与 `cmd/repair`。当前 SDK 补丁只给支持的根会话注册文件工具。子任务没有继承这组工具。参见 [Go 装配](../go/cmd/dsh/sdk_files.go) 和 [TS 装配](../ts/project-files.ts)。

| SDK 配置 | 作用 |
| --- | --- |
| 不传文件补丁 | `sdk-minimal` 的文件工具只有 `read_image` |
| [read.patch.yml](../examples/read.patch.yml) | 增加 `read`，明确关闭写入、替换、补丁。其他插件不受这份文件开关控制 |
| [files.patch.yml](../examples/files.patch.yml) | 增加 `write`、`edit`，用 `fs-observation-policy` 保留当前会话已读的版本 |
| [project.patch.yml](../examples/project.patch.yml) | 再开放 `apply_patch`，支持添加、更新、移动和删除。只在受控的项目目录启用 |

配置替换整个 `tool-fs` 配置对象。插件自己的 `read`、`readImage`、`write`、`edit` 默认开启。`applyPatch` 缺省时跟随 `edit`。只传 `{read: true}` 也会带回修改能力。`read_image` 的独立附件路径规则和这些文本工具的目录约束分开。改变开关后以新请求的工具定义为准，旧的工具提示可能仍在历史中。

- `read` 需要 `file_path`，`offset` 从 1 开始，`limit` 不超过 `readLimit`。默认 2,000 行、每行 2,000 个 UTF-16 单元、窗口正文 50 KiB、流式阈值 10 MiB。`readMaxLineLength`、`readMaxBytes`、`readStreamMinSize` 都是正整数。正文预算包括超长提示和行间 LF，不包括行号与外层标记。文件开头的 UTF-8 BOM 不展示。即使窗口已满，仍继续校验文本和统计行数。课程 Go 与 TS 的缓冲方式可以不同。
- `write` 接受整份 `content`。`edit` 使用非空 `old_string` 和不同的 `new_string`，允许 `replace_all`。按 LF 归一化后数不重叠的字面匹配，默认恰好一处。修改已有文本时按最初 4,096 个 UTF-16 单元采样，CRLF 占多数才恢复 CRLF。整份写入使用给定内容。
- 启用观察策略时，成功读取、确认缺席、写入和删除按会话与解析后的路径记录。新文件可尝试仅创建。旧文件必须先读。未读报 `FS_NOT_OBSERVED`，观察到的版本已变报 `FS_STALE_VERSION`。换目录要重新解析路径。通过模型提示或恢复历史不能补出观察记录。`write`、`edit`、`apply_patch` 仍须通过当前工具目录、已装配的 Hook 与审批、文件前提和实际提交。命令 Hook 需要 Shell 服务，审批实验显式插入 `bash-local`。
- `apply_patch` 的 `input` 是一段完整补丁。先解析，再预演。一次更新里的多段都匹配同一份原文，后一项操作读先前通过检查的草稿。语法错误报 `PATCH_SYNTAX`，上下文或旧行不匹配报 `FS_PATCH_MISMATCH`。预检阶段汇总拒绝并保持磁盘不变。正式提交从头按序执行。首项尚无效果就失败返回拒绝。已有变更后失败会停止，保留已完成项、报告未执行项，客户端检查 `meta.stopped`。新建无旧文本，`diffs` 为空不代表未写。
- 课程端仅允许当前目录下的普通文件。拒绝显式 `..`、越界绝对路径、符号链接组件和只读模式下的变更。Go 用 `os.Root` 约束文件操作，TS 在打开和发布前核对真实路径与文件身份。单个 SDK 服务串行化变更。进程外写者不共享锁。目录替换、最终检查后的并发写和跨平台文件权限仍有差异，不能作为强隔离环境运行不可信宿主任务。
- 课程额外限制单次文本变更和补丁输入为 16 MiB，模拟计划的输出共 64 MiB，最多 512 项。补丁输入最多 250,000 个换行，单次更新最多 4,096 段，匹配原文最多 500,000 个换行。差异对齐的搜索预算为 512 次增删，超过 500,000 个换行的输入会在分行前合并显示为一块。暂不承诺所有原版超大文件、异常编码、Windows ACL、远程提供方和取消时的未知结果。

[三方复现](original-dsh.md#真实文件的三方对照) 分别比较回环模型看到的文本、SDK 调用方的工具结果以及操作后的目录。

## 委派一个只读子任务

在 `go` 目录执行 `go run ./cmd/dsh delegate 'report 3'`。在仓库根目录构建后也可以运行 `./dist/dsh-go delegate 'report 3'` 或 `node dist/ts/cli.js delegate 'report 3'`。这是一条独立的课程命令，由宿主管理当前运行的子任务，不复用其他会话的工具、历史和磁盘目录。

| 时刻 | 允许的输入 | 可见的结果 |
| --- | --- | --- |
| 父回合请求 `subagent` | `description` 和 `prompt` 必填，分别最多 256、4096 个 UTF-8 字节，去掉空白后仍要有内容。只额外接受 `name` 字符串 | 已接受时，工具结果为 `started subagent price` 这类回执，记录 `{"kind":"activation","name":"price"}` |
| 选择名字 | 名字符合 `^[a-z][a-z0-9-]{0,31}$` 且不能为 `lead`。省略时从 `agent-1` 起找最小可用序号 | 先占再启动。同父内的无效、冲突分别为 `INVALID_AGENT_NAME` 和 `DUPLICATE_AGENT_NAME`。本次运行最多启动四个，超出为 `subagent_limit` |
| 子任务执行 | 只传任务文本和只读的 `catalog_status`、`catalog_total`。没有委派能力。父子调用可以重叠 | 子任务有独立消息历史。任务参数中显式传入的内容仍然可见 |
| 宿主交付 | 一份结束通知含 `source` 与文本块 `content`。使用本次运行内的 ID `child-<名字>` | 按完成顺序交给父任务。成功转交最终文字，失败只报告结束原因，不传错误正文或工具记录 |
| 父任务接收 | 父回合先结束。每份通知作为一条用户角色消息发起新回合，保留父历史，此时不再开放工具 | `text` 为最后一次父回答，`activations` 为启动回执数组，`notices` 按到达顺序排列。没有委派时两个数组为空 |

默认用脚本模型。父模型提出一个名为 `price` 的任务。如果环境选择 HTTP 路由，则父子使用相同模型，委派次数由实际回复决定。`DSH_MAX_ROUNDS` 对每个回合分别生效。子回合失败会产生 `stopReason: "error"`，父任务仍可解释错误。父请求失败时取消未完成工作，等待本次子任务退出。命令只接受空或 `default` profile，要求 `DSH_EXTENSIONS`、`DSH_STORE` 为空且不开启审计。`DSH_MAX_ROUNDS=2` 下的 `delegate loop` 可复现已经启动却没能完成的情形。

子任务由宿主启动，`source.kind` 为 `subagent-settled`，`form` 为 `notice`。这个字段是宿主的内部记录，传给 Chat Completions 的是通知文本。这条命令只运行单层、一次性、进程内任务。没有跨进程目录、递归调度、忙时插入、主动发信、后续追问或断电恢复。练习中 `Deliver` 额外用异常通知训练宿主校验，命令的私有队列由宿主直接写入。

[名字预留](../book/19-spawn.md) · [通知交付](../book/20-delivery.md) · [Go](../go/harness/delegate.go) · [TS](../ts/delegate.ts) · [上游实验](original-dsh.md#子任务的启动与交付)

## 在 SDK 里等待父子会话

从[第 21 章](../book/21-tree.md)进入。Go 开发者在 `go` 目录运行 `go test -v -count=1 ./learn -run '^Test21SDKTree$'` 会启动真正的 Go 进程和回环模型，自动关闭进程并清理独立的临时存储。

`--profile sdk-minimal` 默认工具集保持不变。需显式提供 `DSH_HOME`，将 `DSH_STORE` 留空，并追加 `--patch examples/spawn.patch.yml`（仓库根目录下的相对路径）。[配置文件](../examples/spawn.patch.yml)中的 `subagent`、`subagent-spawn-in-process`、`tool-subagent` 必须同时出现，provider 只接受 `spawn`，工具名省略或为 `subagent`。课程只解析这里列出的声明，不能用它加载任意第三方插件。

| 发生的事 | 持久化 | SDK 客户端可见的证据 |
| --- | --- | --- |
| 父模型调用 `subagent` | 输入和命名规则沿用[只读命令](#委派一个只读子任务)。父级独占一组名字，结束后保留名字。上限按同树同时活跃数计算，默认 8，根本身不占名额。恢复时只重建目录 | 工具回执中 `meta.kind` 为 `activation`。重名返回 `DUPLICATE_AGENT_NAME`，达到上限时返回 `ACTIVATION_LIMIT_REACHED` |
| 新建父子关系 | 子档为 `origin: subagent`、`delegationDepth: 1`、`parentSession` 指向父档。任务放在子档的 `agent-message` 中。父档另有 `subagent/catalog` | `subagent.started` 含 `parentSessionId`、`childSessionId`，随后能看到子任务的 `subagent/descriptor` 和父目录记录。不复制父对话或授予父级的 Bash 和图片工具 |
| 子任务结束 | 子档写 `turn/end`，父档另收 `subagent-settled` 来源的通知。它带发送者、结束原因、摘要和可用的末条文字 | `subagent.finished` 用子 ID 填 `agentId`，有 `status`、`stopReason` 和可选的 `lastAssistantMessage`。输出截断时仍可能有文本，状态为 `error` |
| 等待和关闭 | 父级空闲时排新回合，繁忙时插入下一步。等待者先看当前运行、维护和子任务，醒后重新检查 | `session.status` 的 `idle` 仅描述对应会话。`session/wait` 等后代和被唤醒的父回合结束。工作完成还要核对各 `turn/end` 的原因。`shutdown` 会中止挂起的子请求，不能把关机当作交付 |

[Go 的交接顺序](../go/cmd/dsh/sdk_spawn.go)和 [TS 的跟踪集合](../ts/sdk-spawn.ts)都由宿主管理。默认允许一层同进程子任务。仅加载上述三个插件时，子会话看得到委派工具，默认在再次调用时收到深度错误。参见[多层委派](#sdk-多层委派)。V4 使用原版 spawn 的 `continuable` 描述，可由原版读回父目录。父档和子档各自提交，不能保证突然断电时两档同时发布。恢复已完成父任务不会重派已有子任务，也不接受通过公共 `session/resume` 直接恢复子会话。

### 父档的通知与 V4 写权

恢复只从父档已持久化的输入重建待办。孩子的 `turn/end`、文件写入和 `subagent.finished` 各自只能证明对应动作。父档尚无入队记录时，`session/resume` 加 `session/wait` 不会凭空造一条通知。新问题到来时，尚未被消费的通知只交付一次，已成为历史的内容可以随以后请求重发。核对方式见[第 38 章](../book/38-lease.md)。

在 macOS，原生 JSONL 写者取得 `session.lock` 后复核同一个普通文件。路径消失或指向另一个普通文件时，释放旧句柄并重新打开，合计最多三次。持续变化归为 `session_already_open`。若内核报告已被占用，当次就拒绝。其余 IO 错误归为 `session_io`。课程还拒绝最终路径上的符号链接。这个规则只适用于获取会话写权，不改变可取消的缓存锁等待策略。

## 用模型工具控制本地子会话

把刚才的补丁换成 [control.patch.yml](../examples/control.patch.yml)，保留原生 `DSH_HOME` 和空的 `DSH_STORE`。新增的 `session-query-sqlite` 配置为 `path: ":memory:"` 和 `openAt: never`。课程只从父级 V4 目录构造当前树的投影，没有启动通用 SQLite 查询服务。`tool-subagent-control` 让根和本地孩子都能看到下表的工具，在该条目下设置 `config: {interrupt: false}` 可去掉最后一项。子级没有继续委派的权限。`subagent` 条目可单设 `config: {maxActiveSubagents: 1}`，取值须为正的安全整数。

| 发给模型的工具 | 参数与回答 | 关键顺序与边界 |
| --- | --- | --- |
| [list_agents](../book/22-roster.md) | `{}` 得到占用数、上限、根和可续接成员，按登记顺序。缺查询能力报 `SUBAGENT_CONTROL_QUERY_UNAVAILABLE` | 查状态不启动旧会话。`inactive` 包括没有活动回合的成员。回合停止和释放名额之间可能有清理工作 |
| [wait_agent](../book/23-wake.md) | `timeout_ms` 默认为 30000，整数 10000–3600000，非法范围报 `WAIT_INVALID_TIMEOUT`。返回 `{"timedOut":false}` 或 `{"timedOut":true}` | 只看下一步输入，等待不消费。写入日志后唤醒，下一步移除认领的前缀并将其投影成 `user/message`。取消工具和正常到期分别处理 |
| [send_message](../book/24-followup.md) | `{"agent":"price","message":"include-tax"}`。允许根、父子、同树兄弟之间的非自身投递。拒绝给自己发送、陌生路径和无法续接的成员 | 忙时用下一步，空闲时唤醒。退出中的执行者交还锁后重查。冷启动只用已登记的 ID、创建时刻、父级、深度和匹配的 V3 描述打开 V4 子档。旧历史保留，不重发目录和描述。新启动仍产生 `subagent.started` |
| [interrupt_agent](../book/25-interrupt.md) | `{"agent":"price"}`。请求者不能自停或中断活跃兄弟。找不到的多段路径报 `AGENT_NAME_NOT_FOUND`，合法的单个目标没有活跃实例时空操作 | 只请求中断当前执行。由工作者记录 `turn/end` 的 `aborted` 和内层 `parent`，保留名字和后续追问能力。工具回执不等于子任务已经结束 |

发送时，`source.kind=agent-message`、`form=relay`、`senderSessionId` 标识实际发送者。子级刚向父级报告且没有后续输入或工具调用时，结算通知省去重复正文，`subagent.finished` 仍可有最后回答。观察多次激活需要把每次启动与其终点配对，不能把子会话 ID 当成只出现一次的执行 ID。

[Go 控制工具](../go/cmd/dsh/sdk_control.go)、[消息交付](../go/cmd/dsh/sdk_message.go)、[TS 工具](../ts/sdk-spawn.ts) 与 [TS 消息投影](../ts/sdk.ts)分别实现。已覆盖多层本地任务、文本消息和直接工具调用。任意子代理后端、嵌套代码工具对已报告消息的去重、跨档原子提交和在途网络请求接管不在这个边界内。复跑见[原版与双端的控制实验](original-dsh.md#四个子任务控制工具)。

### 把完整回合交给子会话

[示例补丁](../examples/fork.patch.yml)同时注册 `subagent` 和 `subagent_fork`。两者复用名字、名额、任务参数和结算机制。后者只继承最后一个 `turn/end` 及此前事件。首回合调用时 `isSeeded=false`，描述仍写 `provider=fork`。有前缀时，子档先写自己的头、原前缀和 `session/end-seed {inherited:true}`。两种方式都从 `subagent/descriptor` 起对外发送孩子自己的事件。先核验来源、父级、创建时间、深度、边界、标签与已装配的提供者，再做恢复写入。

目录、待处理输入与权限不能靠复制待办状态来接管。孩子按自身身份刷新上下文，在自己的权限和工具范围内继续。多层分支还要排除祖先目录。相同模型、文本请求与一次完整工具往返的证据见[实验](original-dsh.md#在线分支的三方实验)。

### 认领一批输入之后

`agent/inbox/spliced` 的移除与 `step/start` 是不同事件。原生 V4 可在两者之间停止。按事件顺序积累本次提议取出的输入，取消项除外。开步时清空待归还批次，`user/message` 决定历史里实际留下的输入。`turn/end` 的原因是 `interrupted` 时，未开步的一批可按原顺序放回 `next-turn` 队首。再次读取要核对完整归还，不能仅比较 ID。带 `inherited: true` 的分支边界不接管原进程的未开步认领。

[工具开始和结果](../book/37-outcome.md)分别判定。已开始的工具没有留下结果时，补 `TOOL_OUTCOME_UNKNOWN` 并指向对应的 `tool/call`。没有已记起点时补 `TOOL_NOT_STARTED`，无来源序号。两种路径都不自动执行旧工具。

`tool-fs` 配置显式开启时，子任务使用自己的目录和读取记录，项目写锁按运行时共享。子任务初始先写 `subagent/descriptor`、`model/selection`，然后记录显式覆盖的沙箱模式。若审批服务存在，追加带 `source: "delegation"` 的 `approval/policy`，值为 `never`。该值使需要审批的请求被拒绝。受支持的全权限预设还保留预设身份。子任务恢复不会重新套用根会话的预设初始化。

[进程间的交接](original-dsh.md#进程退出时的交接)区分尚未写下、已经写下和已经被模型看到的事件。测试的前提是停止测试进程，随后检查其文件。这些事件没有与外部文件或另一个会话联合提交。

## 从历史计算分支种子

`fork-seed` 从标准输入读一个至多 1 MiB 的 UTF-8 JSON 对象，参数为 `events` 和可选整数 `boundary`。事件从 0 连续编号。切点属于继承范围，默认取完整历史。空历史省略边界时返回空种子，显式指向不存在的事件返回 `INVALID_BOUNDARY`。格式、编号或本课程检查的嵌套关系出错返回 `session_corrupt`。仅折叠选中前缀，不作为原版全事件格式校验器。

输出含 `inheritedEventCount` 和 `events`。保留继承事件，非空时追加 `session/end-seed`。对开放步骤内仍未结算的调用按助手提出顺序补 `tool/result`。见到开始记录的为 `TOOL_OUTCOME_UNKNOWN`，带来源序号。未见开始记录的为 `TOOL_NOT_STARTED`，不编造来源。最后关闭仍开放的 step 和 turn，使用切点的时间。输出本身包含输入前缀，请只用 [合成夹具](../tests/fixtures/fork.json)。命令不重试工具或写入 SDK 目录。

```sh
./dist/dsh-go fork-seed < tests/fixtures/fork.json
node dist/ts/cli.js fork-seed < tests/fixtures/fork.json
```

[第 18 章](../book/18-fork.md) 对照原版分支中的创建、修补和发布边界。

## 从离线 V4 会话创建分支

`fork [--zstd] <parent> <child> [boundary]` 由 Go 和 TypeScript 两个 CLI 分别实现。只在**显式指定** `DSH_HOME` 且没有非空 `DSH_STORE` 时运行。输入是这个原生 SDK 存储中已关闭的 V4 根会话。父子 ID 由 1–64 个 ASCII 字母、数字、下划线或连字符组成，两者必须不同。默认读写普通 JSONL，`--zstd` 选择同一编码的压缩日志。父会话先释放写锁。不要拿个人工作目录练习。

1. 定位父文件，检查编码和独占锁，仅读取日志。已有写入者时拒绝创建。不会顺手升级旧存储或修剪损坏的尾部。
2. `boundary` 使用十进制非负安全整数，包含该事件。省略时取到文件末尾。会话头不计入序号。要求物理文件有完整结尾，验证选定前缀的原生格式和事件关系。后面的事件不进入分支，也没有逐项审计整个父历史。
3. 保留继承部分解压后的原始事件行，按 `fork-seed` 的规则补尾。子文件采用新的头，沿用工作目录并标记 `isSeeded`。在目标处排他发布，已有同名会话不能被覆盖。
4. 命令只返回 `inheritedEventCount` 和 `eventCount`。从工具开始记录处切开，示例继承 19 条，再补 5 条，合计 24 条。另一个 SDK 进程可用 `session/resume` 打开子会话。创建与恢复都不自动重试未结工具。

缺少配置返回 `invalid_config`，ID 不合法为 `invalid_session`。找不到父会话为 `unknown_session`，父会话被占用为 `session_already_open`，目标冲突为 `session_already_exists`。越界为 `INVALID_BOUNDARY`，损坏的前缀或不完整的文件尾为 `session_corrupt`。该命令只分叉会话历史，不修改实际工作目录，不递归复制子代理，也没有给原版 SDK 新增方法。

先用隔离式测试观察一次完整读写。在仓库根目录执行下面的命令。第一条只需要 Go，第二、三条还要先安装 Node 依赖。

```sh
(cd go && go test -v ./learn -run '^Test18NativeFork$')
npm run build
node --test --test-name-pattern='chapter 10 (durable fork|fork seed)' tests/contract.mjs
```

[Go 入口](../go/cmd/dsh/sdk_native_fork.go) · [TS 入口](../ts/sdk-native-fork.ts) · [原版进程实验](original-dsh.md#让原版重新打开分支)

## 在活会话里选择控制器切点

父进程卡在第二轮模型请求，用户想从上一轮分出新会话。此时锁在父进程手里，离线命令不能接管。让持有写锁的会话在已提交长度处截取前缀，再由控制器选择边界。

课程单独提供 `--profile lesson-controller`。`DSH_HOME` 必须显式指定，`DSH_STORE` 为空。使用隔离目录，沿用 `initialize` 与 `session/prompt`，让本进程打开一个原生 V4 会话。然后任选一行发送。下面假设父会话叫 `active`，序号 20 已提交。

```jsonl
{"jsonrpc":"2.0","id":8,"method":"session/fork","params":{"sessionId":"active"}}
{"jsonrpc":"2.0","id":9,"method":"session/fork","params":{"sessionId":"active","atSeq":20,"origin":"side"}}
```

- 省略 `atSeq` 时，先找最近的 `turn/end`，继续纳入它后面的独立事件。遇到 `turn/start`、`agent/inbox/spliced` 或 `surfaceOp="append"` 的 `user/message` 时停在前一条。还没有结束过回合的会话没有默认切点。
- 显式 `atSeq` 为非负安全整数，包含这条事件。如果切开正在执行的工具，按上一节的规则补尾。`origin` 可省略，唯一可传值为 `"side"`，这时新文件头会同时保存 `origin` 与 `parentSession`。可传布尔值 `allowMigration`，该实验只操作已打开的 V4，不触发迁移。
- 成功时 `result` 只有 `sessionId`，值是带 `session-` 前缀的新 UUID。每次调用都建立独立子会话。子文件已经发布，调用者另用 `session/resume` 打开。父进程继续本来的回合，分支不会重放工具，也不回滚外部文件。
- 课程 RPC 的 `error.code` 为 `-32603`，从 `error.message` 区分参数无效 `gateway/bad-request`、本进程没有打开该父会话 `session/not-found` 和没有可用切点 `session/fork-unavailable`。原版应用还负责接入工作区、预设和 Agent。官方 `sdk-minimal` 没有开放该方法，课程的同名 profile 保留未知方法响应。

在 `go` 目录运行 `go test -v ./learn -run '^Test18Controller$'`。再回仓库根目录运行 `npm run build` 和 `node --test --test-name-pattern='chapter 10 live fork' tests/contract.mjs`，检查强制暂停中的父回合、两种日志编码与跨进程续聊。

[Go 如何取前缀](../go/cmd/dsh/sdk_controller_fork.go) · [TS 如何选切点](../ts/sdk-native-fork.ts) · [原版控制器如何核验](original-dsh.md#控制器选哪个切点)

## 尝试日志与实时进度

`DSH_AUDIT=1` 需同时设置 `DSH_STORE`。每次有效 run 在 `<store>/.attempts/<session>/<attemptId>.jsonl` 写执行元数据。每行记录一个事件，`seq` 从 1 开始，字段仅为 `seq`、`type`、可选的 `round` 和 `code`。运行时等待事件记录和文件同步后才进入模型或工具调用。写入失败返回 `audit_io`。提示词、完整模型消息和工具结果留在原有会话或输出路径。

`attempts <session>` 查找当前 store 的尝试，可在未启用写入开关的进程执行，输出按 ID 排列。成功回合的会话记录增加可选 `attemptId`，并成为 `committed` 的依据。末尾 `attempt.failed` 表示 `failed`。其余为 `unclosed`，该状态只说明本次读取看不到终态。最后未写完的一行跳过，带终止换行的损坏行或已提交记录关联的尝试文件缺失时返回 `audit_corrupt`。两种查询均为只读。

RPC 的 `run` 增加可选布尔字段 `events`。当它为 true 且请求带 ID 时，服务器执行期间推送 `{"jsonrpc":"2.0","method":"run/event","params":{"requestId":7,"event":{"seq":1,"type":"turn.started"}}}`。随后依原调用返回 result 或 error。收到 `turn.completed` 表示 loop 已完成，收到最终成功响应才确认应用提交。RPC 仍为顺序服务，进度传输不要求启用尝试日志。

## SDK 工具批次

`--profile sdk-minimal` 下 `DSH_MAX_PARALLEL_TOOL_CALLS` 接受正的十进制安全整数，默认 10。上限按一次模型回复产生的工具批次计算。只有注册时声明并发安全的工具才能共享槽位，独占工具等待本批已有函数体全部结束。工具开始按助手声明顺序登记，结果也按该顺序写日志和填回模型。SDK 关机停止启动新工具体，等待已开始的工具体结束，并为每个调用留下带来源序号的 `tool/result`。 [原版对照与复跑](labs/sdk-parity.md#7-并发派发和有序结算)

在未加其他工具补丁时，POSIX 上原生 SDK 工具目录为 `bash` 和 `read_image`。设 `DSH_PROFILE=default` 可运行使用 `catalog_status` 和 `catalog_total` 的课程用例。`bash` 是独占工具，每个会话首次调用时从当前会话目录启动一个 Bash PTY。命令后的目录和环境变量保存在该 shell 中。命令退出码写到工具文本尾部，非零退出码的正常结算仍是 `is_error: false`。shell 自身退出、超时或被取消时清理原 shell。恢复会话重放已落盘的调用和结果，下一次工具调用创建新 shell。

`--patch` 支持 `persistent-bash` 的 `timeoutMs`、`maxOutputChars` 和 `description`。默认 300000 毫秒和 16000 个 UTF-16 代码单元，剪裁不会拆开代理对。配置补丁替换 profile 提供的插件配置，省略 `description` 时使用插件自带的短描述。超时回填已捕获的输出、超时提示和重置说明。继承给终端的普通环境去除凭据形态名称与 `DSH_*`。 [持久终端实验](labs/sdk-parity.md#35-默认工具目录与持久-bash)

工具文本在剪裁前按流净化。CSI、OSC、两字节逃逸序列和 BEL 被滤掉，CRLF 与单独回车各变成一个换行，退格字节保留。净化过程跨 PTY 数据块延续，结果尾部移除多余换行后附上退出码。 [终端输出实验](labs/sdk-parity.md#36-从终端数据到工具结果)

默认 Bash PTY 为 40 行、160 列。每个终端为已净化的数据保留最近 10,000 行和 4 MiB，读取时从尾部分页，页上限为 1,000 行和 256 KiB，字节剪裁沿 UTF-8 字符边界。工具提取命令标记之间的文本后，再应用 `maxOutputChars`。正常完成时如果命令起点被丢弃，模型收到最早保留的位置和提示。异常退出或超时时，丢失起点才会回退到当前命令的临时输出。 [回滚上限实验](labs/sdk-parity.md#37-长命令输出从哪里开始)

`terminal-bash` 补丁可设置 `backendType`、Bash 的 `shellPath` 与 `shellArgs`、`rows`、`cols`、`scrollbackLines`、`scrollbackMaxBytes` 和 `maxReadBytes`，也可显式设 `shellDialect: bash`。连续补丁中，最后一组 `terminal-bash.config` 替换整组配置，省略字段恢复各自默认值。`persistent-bash` 用自己的 `backendType` 选择后端，默认是 `shell`。两者名称不匹配，或终端参数无效导致后端不可用时，SDK 仍可初始化，Bash 把 `NO_BACKEND` 工具错误回传给模型。子进程设置 `TERM=dumb`、`PAGER=cat`、`GIT_PAGER=cat` 与 `DSH_SHELL=1`。 [终端配置实验](labs/sdk-parity.md#38-补丁怎样改变子进程)

工具只在最新可见读页找到结束标记时回填完成退出码。回滚或读页太小而看不到完整标记时，可以从临时缓冲返回片段，随后仍可使用同一个 shell。 [终端配置实验](labs/sdk-parity.md#38-补丁怎样改变子进程)

每个 PTY 有自己的终端模拟状态。终端输出的原始数据同时送入模拟器与工具文本净化器。模拟器处理光标和设备查询，将回复写进同一个 PTY 的输入，前台程序可以读取。记录工具结果前，先处理已收到的终端数据及由它触发的回复。模型文本沿用净化器和回滚缓冲区的输出。 [终端协议实验](labs/sdk-parity.md#39-终端怎样把查询回给程序)

`persistent-bash` 的工具时限届满后，向该 PTY 的前台进程组发送 `SIGINT`，继续读取中断后输出，再重置会话的 shell。读到命令结束标记后的提示符、终端退出或输出达到静默窗口时，可以结束尾部采集。`terminal-bash.config.idleSilenceMs` 决定静默窗口，默认 3,000 毫秒。`terminal-bash.config.timeoutMs` 为中断后的尾部采集提供上限。默认 profile 用 300,000 毫秒，替换该配置又省略 `timeoutMs` 时采用插件默认的 30,000 毫秒。工具结果保留超时提示，包括仍在可见输出中的命令结束标记。 [超时中断实验](labs/sdk-parity.md#40-超时后什么时候重置)

等待 PTY 输入可写时，继续读取该终端的输出。终端回包与命令按进入写入队列的顺序发送。工具仍可在输入积压时读到中断后的命令结束标记和提示符。

SDK 收到 `shutdown` 或输入流 EOF 时，如果已提交的 Bash 命令仍在执行，向其 PTY 的前台进程组发送 `SIGINT`，按终端时限收尾后关闭 shell。SDK 等待回合结算。持久化的 `tool/result` 用 `ABORTED` 和 `AbortError` 记录取消，引用原工具调用及事件序号。`turn/end` 记录 `aborted`，该回合没有后续模型请求。 [回包积压与关闭实验](labs/sdk-parity.md#41-回包积压与-sdk-关闭)

新 Bash PTY 等待启动就绪后才接受首个工具命令。Bash 的控制标记和可见提示符齐全且前台属于 shell 时可判定就绪。有可见启动输出时也可以按静默窗口推断。启动退出和终端启动时限分别回填 `TerminalError` 的 `STARTUP_EXITED` 和 `STARTUP_TIMEOUT`。工具总时限从调用起累计，若先耗尽则回填 `Error: PERSISTENT_BASH_TIMEOUT after <ms>ms` 及 `is_error: true`，该 SDK 结果不附结构化错误码。启动失败会关闭 PTY，下一次调用重新启动。 [Bash 启动实验](labs/sdk-parity.md#42-bash-何时接收第一条命令)

终端关闭时先清理已追踪的后代，再清理 shell。向仍存活的进程发 `SIGTERM`，对宽限后仍存活的进程发 `SIGKILL`。`terminal-bash.config.disposeGraceMs` 的默认值为 3,000 毫秒。进程身份包含启动时间，后代在脱离终端或换父进程后仍可按之前记录的身份清理。SDK 等独立会话的关闭完成后再回复 `shutdown`。 [Bash 清理实验](labs/sdk-parity.md#43-bash-何时完成进程清理)

启动、`stty -echo; set +H` 和工具命令各有自己的提示符判定。配置 `pollIntervalMs` 默认 50 毫秒，`handoffGraceMs` 默认 500 毫秒，`promptTailGraceMs` 默认 0。收到控制标记后，前台切换宽限延长静默等待。尾部仍是 `dsh> ` 的有效前缀时再加尾部宽限。前台切换宽限以及非零尾部宽限都必须至少等于轮询间隔。初始化指令发送后若终端退出或该次发送超时，回填 `TerminalError` 的 `INIT_REJECTED`，下次调用可以重新启动。 [Bash 提示符实验](labs/sdk-parity.md#44-半截提示符如何影响就绪)

执行命令期间同时观察结束标记和提示符。末页有完整结束标记时按退出码回填。终端退出时回填退出信息并清理。命令缺少结束标记时，受控提示符完整且 shell 重新取得终端前台，可回填已有输出并继续使用同一个 PTY。只有静默或单次发送超时的情况下，后续空发送继续观察，工具总时限仍然生效。 [Bash 部分输出实验](labs/sdk-parity.md#45-没有结束标记时如何回填)

每次发送各自以 `maxReadBytes` 保留净化后的输出。该轮有新增文本时追加到命令的回退文本，没有新增文本时用该轮的空视图替换。此前发生的截断仍然有效。两次发送之间的输出进入全局回滚，也继续参与结束标记解析。部分结果优先从回滚中的开始标记读取。开始标记已被回滚丢弃时，再使用命令回退文本并应用 `maxOutputChars`。 [Bash 多轮捕获实验](labs/sdk-parity.md#46-空发送怎样改变回填)

## SDK 宿主提问

SDK 的 `initialize` 接受布尔值 `approvalRequests`。传入其他类型会返回 `initialize approvalRequests must be a boolean`。 `capabilities.userQuestions` 为 `true` 时启用宿主接答。 `sdk-minimal` 的 `--patch` 同时插入 `user-questions` 和 `tool-ask-user` 后，向模型注册阻塞版 `ask_user_question`。缺少宿主能力时返回 `NO_PROVIDER`。 [宿主提问实验](labs/sdk-parity.md#47-模型提问怎样交给-sdk-宿主)

服务器向宿主发送 `user-question/ask`，携带 `requestId`、`sessionId` 和 `questions`。工具输入的 `multi_select` 映射为 `multiSelect`。JSON-RPC 帧另有一个 `req_` 开头的字符串 ID，宿主用它关联回复。回复必须覆盖每个问题 ID 一次，条目含 `selected` 字符串列表和可选 `custom`。工具把答案编码成一个紧凑 JSON 文本块。明确的 `{ "cancelled": true }` 回填 `ASK_CANCELLED`，无效答案回填 `BAD_ANSWER`，宿主响应错误回填 `PROVIDER_ERROR`。

等待中的会话可以并发，`session/wait` 期间继续读取宿主回复帧。SDK 关闭时对尚未结算的问题发 `user-question.cancelled`，通知携带原 `requestId` 和 `sessionId`。未知或重复的回复 ID 被忽略。

将 `tool-ask-user` 配置为 `mode: timed` 后，调用可用整数 `timeout` 覆盖整批等待秒数，默认 120。有效值为 1 至 2147483 或 `-1`。正数即使缺少宿主也会等到时限，结束后正常回填 `{pending: true, callId, message}`，其中 `callId` 来自模型工具调用。SDK 向仍在等待的宿主发取消通知并忽略同一帧 ID 的迟到答复。`-1` 走阻塞等待，没有宿主时返回 `NO_PROVIDER`。定时等待期间关闭 SDK 会持久化 `UserQuestionError / ASK_ABORTED`，回合以 `aborted` 结算。 [限时提问实验](labs/sdk-parity.md#50-提问超时后怎样继续)

## SDK 工具审批

`sdk-minimal` 插入 `bash-local` 和 `hooks-claude-code` 后，注册工具的已解码调用在进入工具体前运行匹配的 `PreToolUse` 命令 hook。stdin 是一行 JSON，包含会话、目录、工具名、参数与工具调用 ID。JSON 结构化决策的 `hookEventName` 必须匹配触发点。阻止优先于询问，退出码 2 也可阻止。

插入 `approval` 后，`ask` 策略在 `approvalRequests: true` 时通过 stdio 发送 `approval/request`，参数为 `sessionId`、`toolName`、`callId` 和可选 `reason`。只接受 `allowed-once`、`rejected` 和 `cancelled`。只有首个值允许当前调用执行。无可用答复回填 `APPROVAL_UNAVAILABLE`。 `never` 策略在本地拒绝。 `approval/asked` 和 `approval/decided` 在工具结果之前落盘，使用同一个独立的审批 ID。SDK 关闭时仍在等待宿主的审批，日志记录 `unavailable`，工具不启动。 [审批往返实验](labs/sdk-parity.md#48-一次审批怎样放行工具)

原生 Bash 在预执行检查完成之后验证 `command`。缺字段、类型错误和去除空白后没有内容各有诊断。错误事件携带 `ToolArgsError` 和 `INVALID_ARGS`，供模型读取的工具结果包含具体文本。顶层额外字段随原工具参数送到 hook，Bash 执行时只读取 `command`。 [参数校验实验](labs/sdk-parity.md#49-批准之后怎样验证参数)

### 命令检查的边界

同一显式配置识别七个事件。处理器是本机命令。输入包含 `session_id`、`cwd`、`transcript_path`（空字符串）、`hook_event_name`。仅运行已审阅的配置。存储标准错误摘要，勿向标准错误输出凭据或私有内容。单个处理器的结果和最终合并结论分开。

| 触发点 | 什么时间观察 | 结果会去哪里 |
| --- | --- | --- |
| `SessionStart` | 等待初始化，新建对应 `startup`，重开对应 `resume` | `additionalContext` 放入 `next-step`，不自行发起回合 |
| `UserPromptSubmit` | 有新认领的输入时，先连接所有文本块作为 `prompt` | 拒绝以 `blocked` 结束，不把本批写作用户消息。通过时把附加上下文放在本步准备好的消息之后。只有工具结果时跳过 |
| `PreToolUse` | 已解析的调用进入工具前 | 拒绝、询问或继续。拒绝自身仍可交给后置检查 |
| `PostToolUse` | 在前置决策或工具产生结果后，加入正文 `tool_response` | 拒绝只替换为 `HookError / HOOK_BLOCKED` 与直接的反馈，剥离原成功元数据，不回滚外部动作。取消发生在检查期间时，未失败的结果改为 `ABORTED`。按调用分组，在本批结果提交后按序送入 `next-step` |
| `Stop` | 已写 `step/end` 且没有下一步输入时 | 拒绝就用理由继续当前回合。`stop_hook_active` 固定为 `false`。教学版最后一轮仍检查，若需再走一步则以 `round_limit` 结束，不把额外提示留到下一个回合 |
| `SubagentStart`、`SubagentStop` | 孩子开始与结束时异步触发。匹配对象为 `general-purpose`，使用孩子的 `agent_id` | 只有仍在运行的孩子能接收启动处理器的提示。结束处理器只观察 |

本回合内的每个命令以 `handlerId` 关联 `hook/invoked` 与 `hook/result`。取最强要求及所有同级非空理由，按匹配顺序以两个换行连接。`hookSpecificOutput.hookEventName` 必须匹配当前事件。非空提示按产生顺序保留，使用 `role: user` 和 `source.kind: hooks-claude-code`，每个处理器一块。`PostToolUse` 的 `ask` 不触发第二轮审批。后置处理不会隐藏先前的输入或已经发生的副作用。未实现任意插件加载、命令外处理器或请求参数重写。见[对照与实验](original-dsh.md#命令检查怎样影响工具和回合)。

## SDK 会话恢复参数

`session/resume` 只接受非空字符串 `sessionId` 和可选的非空字符串 `permissionMode`。先检查会话 ID，再拒绝未知字段，随后检查权限参数的类型和值。这些检查发生在打开历史前。进程须已初始化，且尚未打开这份会话。没有权限预设服务时，显式指定 `permissionMode` 会失败。省略该字段可按已保存的会话状态恢复；单独恢复不会提交提示。 [恢复参数实验](labs/sdk-parity.md#51-恢复前怎样检查权限参数)

显式 `DSH_HOME` 或 `sessions.config.root` 下找到同 ID 的既有原版会话时，课程 SDK 可以原位恢复 V4 根会话。工作目录从 header 恢复，消息 ID 和已提交前缀保留。课程以原版零起始坐标写文件及发送 `session.event`，在自己的投影内部转换事件引用。写句柄持有旁边的原版写入锁。纯文本模式遇到完整坏行会拒绝恢复，末尾未完成的一行在下一次提交前修剪。更新代际存在时按最高代际检查。 [会话交接实验](labs/sdk-parity.md#82-原版会话文件怎样跨进程交接)

新建 V4 根会话时先解析初始化给出的现存目录，项目键和会话头 `cwd` 使用同一条物理路径。恢复已存在的会话时读取原头和后续目录事件。修改指向该目录的入口别名不会切换工作目录。工具每次仍要检验已经记录的物理目录和相对路径。见[目录实验](original-dsh.md#首次进入项目时固定哪条路径)。

显式设置 `DSH_HOME` 并将 `DSH_STORE` 留空时，新根会话使用 `$DSH_HOME/sessions` 中的纯文本 V4 布局。`sessions.config.root` 可显式选择 V4 存储，配置里的相对路径从进程启动目录解析。仅查询工作目录时，会话仍在进程内。首批持久事件与 header 一起发布，文件名保持唯一。竞争失败的一方收到提示回执和失败的 `turn/end`，`session/wait` 正常结算，`shutdown` 重试后返回写锁或已有文件错误。仍可恢复既有课程日志。Messages 将原始会话 ID 交给 `x-deepseek-harness-session-id`，网络层去掉首尾的 ASCII 空格、制表符及换行。ID 含超出 Latin-1 的字符时，日志仍可保存并恢复，模型请求在本地报 `TRANSPORT`。 [新建会话实验](labs/sdk-parity.md#83-新会话何时发布原版日志)

`sessions.config.compression: zstd` 使用 `session.v4.jsonl.zstd`。header 独占首帧，后续每批事件追加独立的带校验和帧。首次访问存储检查根目录编码，混用纯文本与压缩档会返回 `session_format_unsupported`。完整帧必须通过解码并提供完整 JSONL 前缀。最后一帧被截断时，恢复读取已解出的完整行，首次持久写入截去撕裂帧、用独立帧补写这些行，再追加新事件。 [压缩会话实验](labs/sdk-parity.md#84-怎样从压缩日志恢复完整事件)

隔离存储可迁移最高代际是 V3 的无继承根会话。持有原版会话写锁后读取旧文件，补齐可判定的旧回合终态，重新映射正文引用，再按 V4 投影检查事件。纯文本和 Zstandard 分别发布同编码的独立 V4 文件，V3 文件保留。开放 step 跨越新 turn 时返回 `session_corrupt`。检测到子会话来源、继承历史或其他未支持版本时返回 `session_format_unsupported`。已有非系统首条消息的会话继续使用现有消息面。 [V3 迁移实验](labs/sdk-parity.md#86-旧-v3-会话怎样发布为-v4)

读取 V3 时，根据冻结的 V3 词表辨认事件。未知且带 `ignorable: true` 的事件在 V4 加一个 `plugin:` 前缀。它的顺序跟随新日志，正文、替换操作和引用坐标保持扩展自己的表示。物理引用范围会展开成原坐标列表。两端恢复 V4 时保留未知可忽略事件，消息面和模型请求跳过其正文。未知必需类型拒绝恢复，已知事件即使标注可忽略也依旧使用自己的校验。 [V3 扩展事件实验](labs/sdk-parity.md#87-旧扩展事件怎样保留自己的含义)

迁移已知消息正文时，V3 的非原生块类型加 `plugin:` 前缀，块内字段和工具参数保持原值。会话可以保存此类历史，后续 Messages 序列化遇到无法表示的块时在本地结算 `UNSUPPORTED_CONTENT`。V3 `request/header` 中的工具定义若直接携带 V4 专用的 `deferLoading` 则拒绝迁移。工具 `parameters` 内同名属性属于调用者的 schema。 [V3 消息块实验](labs/sdk-parity.md#88-旧消息块何时能进入模型请求)

缺少 `source.sections` 的旧文本系统消息保留原值，恢复投影会标记待重建。下一次模型步骤用当前配置替换仍在消息面的系统首条记录，记录 `reset: true` 和对应的旧序号。 [旧系统提示实验](labs/sdk-parity.md#89-旧系统提示怎样在续轮前重建)

独立 V2 根会话中的首个 `step/start` 后插入空系统首条记录。变化过的 `request/header.header.system` 在同一步的旧请求头前替换这个节点，原请求头移除系统文本，并去除空工具列表及空 adapter 默认项。合成 ID 由源会话 ID、源序号及事件名确定。新写出的 `developer/message.data.headerSeq` 使用 V4 的零起始引用。先前课程档中的精确自引用可在接在请求头后的场景通过读侧投影恢复。 [V2 请求头迁移实验](labs/sdk-parity.md#90-v2-请求头怎样迁移成系统消息)

独立 V1 根会话支持完成且连续的文本分片。已完成助手消息的旧引用须按顺序覆盖整个分片组，归并后正文保存为该消息的 `stream`。无版本后缀的 V0 根档可将平铺的用户及助手正文规范化为带旧会话 ID 和源序号的消息。V0 的 `header.messagePrefix` 在字段是数组时移除，旧 fallback 原因拒绝迁移。 [V1 分片迁移实验](labs/sdk-parity.md#91-v1-助手分片怎样并入消息) · [V0 消息迁移实验](labs/sdk-parity.md#92-v0-平铺消息怎样恢复身份)

支持迁移 `isSeeded: true` 的 V3 历史会话，存在的 `parentSession` 原样保存。至少存在一条 `session/end-seed` 记录带 `inherited: true`。补写回合终态时该标记与其他事件一起重新编号。此阶段覆盖持久历史恢复，已有子代理目录仍使用单独的准入限制。 [继承边界实验](labs/sdk-parity.md#93-带继承历史的-v3-边界怎样移动)

V3 父档迁移时可从保留的直接子会话补齐 `subagent/catalog`，按创建时间和子 ID 排序。只用继承边界之后的描述判断当前子会话类型。无法确定类型时保留身份和创建时间，标为 `unknown`。发布前复核选中的文件，父子材料冲突时拒绝发布。SDK 直接恢复带 `origin: subagent` 的已有 V3/V4 文件时返回错误并指向其根会话。 [子会话目录实验](labs/sdk-parity.md#94-旧父会话怎样补齐子会话目录)

`sdk-minimal` 插入 `bash-sandbox`、`approval` 和 `permission` 后，新的会话写入预设名、沙箱模式和审批策略。显式恢复先查预设目录，再打开会话。变更顺序为 `permission/preset`、`sandbox/mode`、`approval/policy`，没有变化的设置沿用原事件。模型在恢复后的首次工具执行中使用持久化的沙箱模式。macOS 持久 Bash 创建 PTY 时由内核限制文件写入。工作区可写还包含原版规定的系统和用户临时目录。 [权限预设实验](labs/sdk-parity.md#52-权限预设怎样约束-bash-写入)

同时插入 `commands` 后，`session/query` 将带预设名的 `/permission` 和 `/权限` 路由到原生命令。单独的 `/permission` 和直接发送给 `session/prompt` 的文本仍进入模型。未知预设和图片附件会返回命令错误，随后按同一个命令 ID 关联完成通知和回执。沙箱模式变化遇到仍在启动或运行的持久终端时，日志记录已尝试的预设身份和命令错误，RPC 返回 `-32603`。已启用的沙箱与审批保持原值。策略成功变化时，带 `source.kind: user-approval` 的消息排入下一步。正常关闭时尚未入模的提示会从队列清除。 [活会话权限实验](labs/sdk-parity.md#53-活会话怎样切换权限预设)

## SDK 会话工作目录

`session/working-directory/get({sessionId})` 和 `session/working-directory/set({sessionId,path})` 都返回 `{cwd}`，并能创建尚未打开的会话。set 的相对路径以该会话当前目录为基准。只有现有目录可以生效，符号链接会规范化。get 会在当前目录消失时回到最初的目录。

目录切换先写 `workspace-root/change` 并排入 `next-step` 通知，再返回回执。通知随下一步请求进入模型。初次请求和目录变化时会附带 `runtime-context` 快照。课程旧格式把一次移动和产生的通知合写一行，也合写步骤之前的认领和输入。原生 V4 会把认领、开步与输入分成多条事件。若进程在其间退出，须按[已写完的前缀](../book/35-prefix.md)恢复。会话创建目录在课程 store 中的 `.sdk/<session>/origin.json`。 [原版对照与复跑](labs/sdk-parity.md#9-工作目录从宿主进入下一步)

## SDK 查询与原生命令

默认 `sdk-minimal` 的 `session/query` 按提示接收斜杠文本，返回 `{kind: "prompt", messageId}`。设置 `DSH_SDK_COMMANDS=compact` 可挂载 `/compact` 及 `/压缩`。匹配输入允许两端空白，命令只接收单文本块。命令返回 `{kind: "command", execution: {commandId, result}}`，同一个 ID 用于 `command/run`、`command/done` 和 `session.query.completed`。收到 `finishReason: "error"` 表示原生命令已经结束并主动报告失败。

同批标准输入可以包含多个独立 JSON-RPC 请求。普通提示在完成内容准备后才能入队，同一批中无需等待附件准备的原生命令可以先准入。队列变更仍由会话串行提交，回执和后续通知按各自请求或消息 ID 关联。已经收到回执的普通提示保留其认领的步骤。 [同批请求分派实验](labs/sdk-parity.md#65-同批-sdk-请求怎样完成准入)

支持附件的原生命令先记录 `command/run`，再解码、校验并发布附件。准备期间，会话可以接纳其他就绪输入。处理函数收到完整附件后才决定是否变更模式或排队。坏图按同一命令 ID 记录 `command/done` 并返回命令错误。合法图片附到 `/plan off` 时由命令回绝。 [命令附件准入实验](labs/sdk-parity.md#66-带图命令何时开始和结算)

同一批读取中，`shutdown` 会阻止仍在等待会话准入的计划命令。命令请求返回 `SDK server is shutting down`，尚未分配命令 ID 或写入模式。此前已提交并收到回执的模式切换可在重新开进程后恢复。 [关闭准入实验](labs/sdk-parity.md#67-同批关闭怎样影响未准入命令)

首次 `initialize` 发布路由前，合法的会话请求返回 `-32603` 与 `SDK server is not initialized`。这包括与初始化一起读到的提示、查询、恢复、等待和工作目录读写。拒绝的会话请求不进入后续处理。调用方收到初始化成功回执后可重新提交。 [初始化准入实验](labs/sdk-parity.md#68-初始化何时开放会话请求)

`session/wait` 在就绪检查前要求字符串 `sessionId`，工作目录请求要求非空字符串，目录设置还要求字符串 `path`。等待只查询当前进程的会话表，未打开时返回 `unknown SDK session: <sessionId>`。重启后可先用 `session/resume` 将已保存的会话接回当前进程再等待。未注册的方法返回 `unknown DeepSeek Harness SDK runtime method: <method>`。 [等待与目录校验实验](labs/sdk-parity.md#69-等待怎样查找当前进程的会话)

普通提示的来源可包含 `clientTimeZone`。显式 `timeZone` 必须是字符串 `UTC` 或 ICU 能规范化的 IANA 区域名称，非法类型和非法名称分别由分派层与输入路径拒绝。省略时采样进程时区，采样结果无法规范化时省略来源字段。入队之后随消息 ID 持久化，恢复不重新采样。原生命令检查显式时区但不写入普通提示来源。 [时区记录与恢复实验](labs/sdk-parity.md#70-提示何时采样并保留时区)

`session/query` 先允许 `sessionId`、`contentBlocks` 和 `timeZone`，检查时区类型及非空内容数组。文本块只接受 `type` 和字符串 `text`。编码图要求字符串 `data`、受支持的 `mimeType` 与可选字符串 `name`。图片引用在这一层只检查是否为对象。验证内容结构后再检查 SDK 就绪状态、时区名称和命令路由。命令只允许一个文本块与可选的编码图片。普通提示的持久附件校验仍由后续输入路径处理。 [查询校验实验](labs/sdk-parity.md#71-查询在哪一层检查内容)

普通 `session/prompt` 在检查时区后打开会话，再读内容数组。缺失或结构错误的数组无输入回执，已打开的会话可用 `session/wait` 查询。成功入队的空数组、空白文本和文本附加字段原样记录。Messages 会省略空文本与用户来源的推理及工具调用块。它保留空格，文本报文只投影 `type` 与 `text`。无法投影的扩展内容返回回合错误 `UNSUPPORTED_CONTENT`，内容仍随 SDK 会话事件恢复。 [普通提示实验](labs/sdk-parity.md#72-普通提示怎样保存原始内容)

普通提示转换编码图时只使用 `data`、`mimeType` 和 `name`，入队内容是持久引用。批次先验证所有 Base64，再依次检查编码图数量、总字节和声明媒体类型，之后验证单图字节及栅格并规范化名称。已有附件引用不占编码图批次名额。全部图片完成准备后才写入对象。`session/query` 的路由字段检查仍发生在这个批次之前。 [编码图批次实验](labs/sdk-parity.md#73-编码图批次按什么顺序校验)

`--patch` 的 `attachment-local.config` 支持 `maxImagesPerMessage`、`maxMessageImageBytes` 与 `maxImageBytes`，默认分别为 20、200 MiB 和 50 MiB。`maxImagePixels` 和 `maxImageDimension` 分别限制源图的解码像素和单边，默认 6400 万像素及 65535 像素。配置值须为正安全整数。后一个补丁替换这组设置，未提供的值采用默认值。普通提示、原生命令和 `read_image` 共用源图尺寸限制。 [字节限额实验](labs/sdk-parity.md#74-图片限额怎样通过配置生效) · [图片尺寸实验](labs/sdk-parity.md#77-源图准入和保存尺寸如何配置)

手动压缩挑选保留最新尾部且工具调用成对的序号区间。压缩的摘要、替换事件和成功结束写成一个提交单元。重放从 SDK 时间线导出模型历史，原始回合文件仍可用于查阅。 [原版对照与复跑](labs/sdk-parity.md#10-斜杠查询和手动压缩)

## SDK 图片

`session/prompt` 和 `session/query` 接收混排文本和图片的 `contentBlocks`，也接受纯图片输入。上传图块的字段为 `{type: "image", data, mimeType, name?}`。其中 `data` 是标准 Base64，输入格式支持 PNG、JPEG、WebP 和 GIF。SDK 的单帧上限为 270 MiB。

`normalizedImageMaxPixels` 和 `normalizedImageMaxDimension` 控制保存副本，默认 4194304 像素和单边 8192 像素。先应用像素数，再应用单边上限，按比例向内缩放。`normalizedImageMaxBytes` 默认 4 MiB，用作编码目标。找不到满足目标的结果时，保存同尺寸候选中最小的一份。历史引用按存储对象的哈希和元数据校验，恢复时可以读取按较宽配置保存的对象。准备供应商请求时再应用当前模型的预览与字节预算。 [图片尺寸实验](labs/sdk-parity.md#77-源图准入和保存尺寸如何配置)

在提示回执之前校验编码图并发布内容寻址对象。用户消息事件保留有序图块 `{type: "image", attachment}`，引用含 `attachmentId`、`mediaType`、`bytes`、`width`、`height`，以及可选的 `name` 和 `originalDimensions`。对象目录按哈希前两位分桶，文件名使用完整哈希。普通提示复用已有引用时，SDK 校验引用结构，实际对象读取留给模型适配器。原生 `/compact` 收到图片会结束命令并报告附件错误。

上传和 `read_image` 先检查动画 WebP 的画布像素和单边，再通过解码器验证容器并解码首帧。合法动画保存首帧，损坏容器在附件发布前失败。归一化在缩放前应用嵌入 ICC。无嵌入配置的 CMYK 使用默认 CMYK 配置，RGB16 可使用 16 位 P3 中间色域。最终保存为单帧 8 位 sRGB 图像。Go 的动画解码使用匹配版本的 libvips。 [动画和色彩实验](labs/sdk-parity.md#81-动画首帧和内嵌色彩如何保存)

`attachment-local.config.dshHome` 优先，且相对路径按 SDK 进程启动目录解析。省略时优先使用非空的 `DSH_HOME`，两项环境路径都未设置时使用 `~/.dsh`。该布局的源图和预览分别位于 `attachments/v1/objects` 与 `cache/attachments/request-images`。仅设置课程的 `DSH_STORE` 时继续使用其 `.attachments/v1` 布局。会话存储和工具工作目录仍各自解析，Files 租约继续由供应商索引规则定位。 [附件目录实验](labs/sdk-parity.md#78-附件源图和预览放在哪里) · [默认附件目录实验](labs/sdk-parity.md#79-默认附件目录如何兼容旧会话)

在默认 Harness home 布局下，视觉路由只在主目录没有该对象时尝试读取课程旧对象。成功回退后，预览与路径说明跟随该对象的实际目录。主目录对象损坏或不可读时走传输重试。默认目录上传仍只把新对象写到主目录，已有历史不需要迁移。显式配置 `dshHome` 的进程使用该目录独立读写。 [默认附件目录实验](labs/sdk-parity.md#79-默认附件目录如何兼容旧会话)

`deepseek-official` 默认将 `deepseek-flash` 设为视觉模型。没有显式模型目录时，可用 `DSH_VISION_MODELS` 添加逗号分隔的精确模型 ID，例如 `kimi/k3.1-pro`。模型目录用 `inputModalities` 中的 `image` 显式启用视觉能力。视觉模式读取并校验对象，最多处理 600 个图片位置及 128 MiB 的请求图像字节。纯文本模式用含短哈希的占位符替换所有图块，包括此前已卸载的图块。切回视觉模式时按历史卸载事件投影。 [原版对照与复跑](labs/sdk-parity.md#13-图片超限后的持久卸载)

文本模式会在对象缺失或损坏时继续发送占位文字。视觉模式在准备请求时遇到这类读取错误，走普通传输重试。用默认策略最多重试五次，最终 `turn/end` 返回 `{kind: "error", error: {code: "TRANSPORT", message: "DeepSeek Messages transport failed"}}`，期间没有 Files 或 Messages 请求。此时回合中的用户引用仍可在文本路由下恢复。 [持久图片读取实验](labs/sdk-parity.md#75-持久图片何时读取)

视觉模式优先通过 Files API 上传请求版本，Messages 中使用 `{type: "file", file_id}`。同一 API 根、凭据和变体策略键在到期前一小时之前可复用上传记录。服务端拒绝旧 ID 时失效对应策略键的记录，单个模型调用最多重发一次 Messages。任何图片无法取得文件 ID 时，所有图片一起改用内联，Base64 编码总量上限为 20 MiB。 [原版对照与复跑](labs/sdk-parity.md#12-files-api-上传复用与失效)

两端读写原版格式 `llm-deepseek/files-v3.json`。索引根目录依次取显式 `DSH_HOME`、显式 `DSH_STORE`、`~/.dsh`。认证头只参与作用域计算。有效记录可无锁读取，修改通过原版 PID 写锁串行化。更新按作用域、变体和原 Files ID 定位旧记录。课程旧租约首次命中时迁移毫秒时间和图像变体元数据，无需再次上传。 [原版与双端索引实验](labs/sdk-parity.md#29-原版的-files-租约磁盘索引)

在 `--patch` 的 `llm-deepseek.config` 中显式设置 `fileQuotaCleanupBatch` 可启用配额回收。值为 1 到 1,000 的整数，限定每批最多回收的文件数。Files 上传返回配额错误后，适配器按当前连接逐页列出库存，按原版的 `dsh-` 文件名前缀识别候选，从最旧的开始回收。同一适配器中同时等待的上传各取一个回收名额。每次上传最多进入一次配额回收，普通限流和配额重试共享最多两次追加尝试。缺省走内联回退，回收未能取得新 Files ID 时也走该路径。 [原版与双端实验](labs/sdk-parity.md#28-原版的-files-配额恢复)

图片超限时，SDK 将 `image/offload` 写入会话，再重试当前模型步骤或摘要。事件数据为 `{targets: [{seq, imageIndexes}]}`，以当前消息事件序号和消息内图片序号定位。重复附件按出现位置分别计数，已有卸载仍占原序号。Files 预算的移除粒度为 64 MiB，内联默认 10 MiB，数量默认 20 处。减小视觉请求限制时可用 `DSH_MAX_IMAGES_PER_REQUEST`、`DSH_IMAGE_OFFLOAD_COUNT_QUANTUM`、`DSH_MAX_INLINE_REQUEST_IMAGE_BYTES`、`DSH_INLINE_IMAGE_OFFLOAD_BYTE_QUANTUM`，分别设置数量、数量粒度、编码字节和字节粒度。参数是正十进制整数，粒度不得大于对应限制。 [原版对照与复跑](labs/sdk-parity.md#13-图片超限后的持久卸载)

普通步骤在卸载前提交 `assistant/attempt`。它的流只有一条失败的 `finish`，错误码为 `IMAGE_OFFLOAD_REQUIRED`，`offloadImages` 是本次要卸载的出现次数。描述标明 Files 的 `raw` 预算或内联的 `base64` 预算。同一步直接基于新投影发起下一次请求，普通重试配额保留。摘要超限写入当前压缩序列，在同一笔摘要内重试。 [失败尝试与恢复](labs/sdk-parity.md#26-记录图片预算失败尝试)

SDK 的 `read_image({file_path})` 以当前会话目录解析相对路径，支持 PNG、JPEG、WebP 和 GIF。扩展名和模型能力先于文件读取检查，无扩展名时按读取后的文件签名识别格式。成功时工具结果记录实际路径 `meta.path` 和有序的文件说明、图片引用，成功回合将图片保存为 `tool_content_blocks`。Messages 在对应 `tool_result.content` 内携带图片，适用同样的 Files API、纯文本降级和卸载规则。视觉请求与卸载占位会标明本地规范化对象的可读路径。 [原版对照与复跑](labs/sdk-parity.md#14-让-read_image-的结果回到模型)

`read_image` 的一条工具结果含一张图片，读取上限取 `attachment-local.config` 的 `maxImageBytes` 与 `maxMessageImageBytes` 中的较小值。查到文件已超限或实际读取超过上限时，工具返回 `FS_TOO_LARGE` 和纯文本错误。其他已结算的工具结果继续交给模型。 [工具图片限额实验](labs/sdk-parity.md#76-read_image-何时拒绝超限文件)

SDK 的 Messages 工具结果显式携带 `is_error`。成功回填使用 `false`，失败回填使用 `true`。

### 请求图像尺寸与令牌压力

DeepSeek 视觉请求按 14 像素补齐网格，再按每轴三个网格计算一个视觉单元。单图上限为 1,024 个视觉令牌，发送尺寸另外限制最长边 4,096 像素。需要投影时按长边等比例缩小，透明源用 WebP，不透明源用 JPEG，优先取质量 85、75、60 中第一个达到 2 MiB 目标的版本。尺寸已合适且在目标字节数内时直接复用源字节。请求文本同时标出发送尺寸及本地规范化对象尺寸。

启动 `--profile sdk-minimal --patch <file>` 可读取 YAML 中的 `llm-deepseek.config.models`。目录项支持 `id`、`name`、`description`、`contextWindow`、`inputModalities` 和两项图像策略。视觉模型的 `imagePixelBudget` 可以是正整数或表示 `512×512` 总像素的 `low`，它替代默认网格来决定请求尺寸。`imageTargetBytes` 的取值从 1 字节到 32 MiB，改变编码的优先目标。三档质量均超过软目标时，选取仍符合 32 MiB 硬上限的最小图片。多份模型目录补丁按参数顺序应用，后出现的 `models` 整体替换此前目录。 [配置与六路由实验](labs/sdk-parity.md#27-原版的逐模型图像策略)

变体缓存跟随源对象的存储布局，分别位于 Harness home 下的 `cache/attachments/request-images` 或旧课程目录的 `.attachments/v1/request-images`。键包括源附件哈希、目标尺寸、字节上限和编码策略。两种语言共享文件和每键锁。每次发送前先校验源对象，再用实际字节、尺寸、编码和透明通道过滤缓存命中。缺失或无效的文件在锁内重建并原子替换。直接使用源字节的图片无需创建变体。 [原版对照与复跑](labs/sdk-parity.md#25-跨重启复用请求图像变体)

需要重新编码时，两端沿原版的尺寸、色彩和质量策略处理。Go 直接加载 libvips 8.18.7，缺少匹配库时使用课程编码器。已存在的有效源对象、预览缓存与 Files 租约继续按原引用读取。 [图片字节实验](labs/sdk-parity.md#80-怎样对齐图片编码字节)

压缩压力按实际路由定价。视觉图像按预定发送尺寸的视觉令牌和图片说明计价，卸载位置或纯文本路由按发送的占位文字计价。摘要范围选择和收缩判断使用路由估价，`shadowedTokenCount` 保留结构估价供事件重放。 [原版对照与复跑](labs/sdk-parity.md#24-请求图像尺寸与令牌压力)

## SDK 请求头与生成参数

`initialize` 可传正安全整数 `maxTokens` 及 DeepSeek 推理档位 `off`、`low`、`high`、`max`。未指定时，DeepSeek SDK 路由默认 `high` 和 256000。恢复时取待生效选择，若没有则取最后一次请求实际用过的路由。路由相同且调用方未指定推理档位时，沿用该选择中的显式档位。输出上限按本次初始化和适配器默认重新选择。Messages 请求中 `thinking.type` 和 `output_config.effort` 由实际档位决定。

V4 会话恢复时先补齐被中断的回合。[审批中断实验](original-dsh.md#在第二笔审批时关掉进程)将已结束、已开始但缺结果、尚未开始三种调用放在一次回复内，验证两次重开后模型收到的顺序。若日志末尾还没有 `session/end-seed`，写入该标记，宿主只看到正常的恢复回执。当前初始化的模型选择有变化时，再持久化并通知 `model/selection`，此时不发模型请求。后来的请求头使用相同的选择后，待生效状态结束。 [恢复与模型选择实验](labs/sdk-parity.md#85-恢复时怎样保存待生效的模型)

普通请求发出前按需落盘 `request/header`，含 `header.config`、可选的 `adapterDefaults` 及按发送顺序保存的工具 schema。日志首条为 `initial`，恢复后本进程首条为 `resume`，同一进程变更快照为 `change`，相同快照开启新序列为 `series`。新序列与前三种原因同时发生时，头事件携带 `startsSeries: true`。路由及模型容量另由 `request/context` 在变化时记录。图片卸载后的同一步重试、成功摘要替换后的下一次普通请求均新开序列。 [原版对照与复跑](labs/sdk-parity.md#15-请求头生成参数与请求序列)

## SDK 项目说明

[第 45–50 章](../book/45-roots.md)用[显式配置](../examples/instructions.patch.yml)向最小 SDK 加入 `agent-instructions`。`commands` 和 `command-compact` 同时出现时启用 `/compact`。原有 `DSH_SDK_COMMANDS=compact` 入口仍然可用。`maxBytes` 必填，非正值停用。`maxSourceBytes` 默认 1048576 字节。两端接受整数字节和单段标记名，忽略含分隔符、空串和点路径的候选文件名。原版 [配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/config.ts#L40-L87) 的标记路径选择更宽。

1. 先读显式指定的 `DSH_HOME` 和 `DSH_AGENTS_HOME` 下的 `AGENTS.md`，然后从最近的 `.git` 标记到当前工作目录。无标记时只读当前层。默认每层按 `AGENTS.md`、`CLAUDE.md`、`AGENTS.local.md`、`CLAUDE.local.md` 排列。原版会使用默认的个人说明目录，课程的读取需要显式路径。项目读取位置限制在选定根下。两端针对本机 UTF-8 普通文件，符号链接解析、并发替换和原版远端文件提供方有差别。
2. 两个全局位置共用一个去重集合。各项目目录独立比较裁去首尾空白的内容，版本摘要取完整原文。先尝试整体渲染。混合来源超限时分开预算、合并外框，合并后还得满足两倍限制。省略、截断的标记也计算在内。正文中的关闭标签转义。项目说明是用户角色的上下文，不能增加工具授权。
3. `user/message` 的 `source` 为 `{kind:"agent-instructions",form:"instructions",changes:[…]}`。首次和完整替换含 `baseline:true` 与 `baselineIdentity`。身份取相对项目根、标记数组、两种上限与两个候选数组。每项变化用 `scope` 记录目录、空字符和文件名，`path` 为展示路径。`set`、`replace` 带 `digest`，`remove` 不带。直接生成的说明位于已领取输入后和工作目录快照前。
4. 成功且未取消的 `read`、`write`、`edit` 才会触及当前目录以下的新层级。前一步结束后，本批合并到下一步队首；课程的合并次数不同于原版按执行逐个投影。再检查基线和先前触及的有效位置，无法判断时放弃本组更新。变更只依据已交付消息，重启和压缩要从保留的投影还原。详见[三方实验](original-dsh.md#项目说明怎样进入下一步)。

## SDK 本地技能

[skills.patch.yml](../examples/skills.patch.yml) 在最小配置上加入 `skill` 服务、`skill-filesystem` 本地提供者和 `tool-skill`。Go 与 TS 的 `status-only` 限制同时隐藏工具、提示和直接注入。只有提供者没有技能服务会被课程配置校验拒绝。这里的 `skill` 参数为 `{"name":"price"}`，成功返回 `<skill_content>` 文本与本地资源基目录。正文是模型输入，宿主不执行里面的文字。

- 逐层向上找到最近的 `.git`，无标记时使用本步目录。来源从项目的 `.dsh/skills`、`.agents/skills` 到自定义目录、显式 DSH 和 Agents 用户目录、随包目录。可关掉默认根。扫描第一层 `*.md` 和第二层 `SKILL.md`。合法 YAML 头必须有名字和描述，模型与用户有独立开关。先按名字取胜者，再按调用方权限和 `excludedSkills` 过滤。
- 步骤只从当批已接受、`source.kind=user` 的文本块识别完整 `/name` 词。按第一次出现顺序去重，每个获准的名字生成一份 `{kind:"skill-invocation",form:"instructions",name}` 的用户角色消息。它不消耗下一步收件箱。未知、排除和不接受用户点名时，保留原话并跳过展开。
- 模型调用时分别检查索引和新读的文件。非法参数返回 `INVALID_ARGS`，模型入口关闭返回 `SKILL_NOT_MODEL_INVOCABLE`，缺失、改名和管理员排除均返回 `SKILL_NOT_FOUND`。加载正文不会建立项目编辑所需的观察。`edit`、`write` 的文件成功发布后立即检查是否需要清理索引，后置检查不改变这一事实。
- 追加的目录来源为 `{kind:"skill-catalog",form:"catalog",entries:[{name,description}]}`，必要时加 `incomplete:true` 或 `update:true`。按名排序，压平空白，描述默认最多 500 个 UTF-16 单位。首次完整空目录不发送，已发布过再发生变化时发完整替换，空数组显式撤回。两个空数组的完整性不同也要更新。快照不完整时下次重新发现。
- 视图记录历史上是否发过目录和当前可见的最后一份目录。压缩遮住旧消息保留发布历史。会话恢复不会再执行历史中的 `/name`。启用项目说明时已核对首步顺序为用户输入、项目说明、工作目录、技能目录、直接点名正文。未生成的项省略。

边界见[技能三端实验](original-dsh.md#技能目录和正文何时进入请求)。普通文件限 1 MiB，只从显式选择的用户目录读取。默认在请求边界重新扫描，`watch:false` 用按工作目录的有界缓存，等待工具变更、改名或重启。没有复刻原版的文件监听线程、全部 locale 排序、动态覆盖、URL 提供方和上游技能桥接。

## SDK 项目搜索

显式使用 [搜索样例](../examples/search.patch.yml) 的 `tool-fs-search`，指定布尔值 `sampleOverCapGlobResults`。课程端在 `status-only` 下不挂载。每次工具执行重新取得工作目录，模型只能给 `pattern`、可选的 `path` 和内容搜索的 `include`。搜索不产生文件版本观察，不授权编辑。工具说明、指导语、注册和重启后的历史可见性分别验证。配置与会话历史的关系见 [对照实验](original-dsh.md#找出总价函数)。

| 参数 | 默认值 | 行为 |
| --- | --- | --- |
| `globMaxResults` | 100 | 超出后取按修改时间排序的前若干路径，或按搜索根的第一段轮流分名额 |
| `grepMaxMatches`、`grepMaxLineBytes` | 250、2000 | 先数全部命中再保留前若干条。行长预览不截断 UTF-8 码点，截断说明在预算之外 |
| `searchMetaMaxBytes` | 65536 | 单独限制卡片 JSON。按完整路径或文件组保留，第一项允许突破软限制 |
| `rawOutputMaxBytes`、`stderrMaxBytes` | 20000000、65536 | 原始 stdout 不全拒交，stderr 仅保留末尾用于失败分类 |
| `timeoutMs`、`graceMs` | 30000、3000 | 课程端直接计时，中断后给子进程清理时间，原版依靠宿主装配的超时策略 |

课程只接受 1 到 2147483647 的整数预算。`glob` 查隐藏与忽略文件并排除指定版本控制目录，`grep` 使用内容搜索的忽略规则，按命中行分组。两端均使用独立子进程且禁用配置。Go 可指定绝对路径 `DSH_RG_PATH`，否则在 PATH 查找 `rg`。TS 默认读 npm 平台包，受控测试也支持同一显式路径。原版使用随包程序。三端对照统一使用锁定版本。原版不提供课程的路径覆盖选项。

错误区分 `INVALID_ARGS`、`SEARCH_INVALID_PATTERN`、`SEARCH_FAILED`、`SEARCH_ABORTED`、`SEARCH_RAW_OUTPUT_OVERFLOW`。正常无匹配是空结果。搜索内部的中止与[工具超时策略](#sdk-工具截止与计时器)最终交给模型的 `TOOL_TIMEOUT` 分层处理。外层取消沿用工具中止流程。显式越界路径或指向外部的别名会在课程端提前拒绝。检查与外部程序按名字打开之间仍有竞态窗口，不提供操作系统级隔离。路径按换行分隔时不保证文件名自身带换行的行为。缺少保存服务时只提示缩小范围。

## SDK 分页与长结果

- [示例](../examples/spill.patch.yml)的 `spill-local` 提供本机存储。省略 `root` 时每个进程按需创建私有临时目录。重启要继续使用同一路径时，请显式配置专用目录并复用会话。`cleanupPeriodDays` 默认 30，设 0 关清理。课程仅在首次使用显式根目录时尝试清理匹配的过期普通文件，拒绝目录别名，未实现原版对默认历史目录的扫描。
- 搜索页的大小限制和 `spill-policy.maxInlineTokens` 分开判断。前者在已接受的直接调用上另存按相同规则预览过的完整清单。后者未提供上限时不缩减，提供非负整数时按块估价。`read` 跳过这一层。保存失败、没有存储、无法可靠计价或提示本身超额时保留原输出。保存成功后提示仍可能无法展示。
- 取回路径属于当前会话，跨项目允许对相应托管文件做 `read` 和 `grep`，不扩大写权限。图片用附件仓库的路径、类型与尺寸作为取回说明，需单独保留附件。保存清单不创建源文件的观察记录。见[原版对照](original-dsh.md#超长结果如何保存和回读)。

## SDK 任务清单与两类提醒

- [教学配置](../examples/todo.patch.yml)用 `tool-todo` 注册 `todo_write`，必须提供布尔值 `allowParallelInProgress`。`todos` 总是完整数组，每项为 `content` 和 `status`。去空白后内容不可为空或重复，状态取 `pending`、`in_progress`、`completed`。关闭并行时最多一个进行中。`todo/write` 保存快照，模型回执只列各状态计数。`turn/start` 清除当前回合面板。
- `reminder.enabled` 默认关闭。`intervalSteps` 默认 64，`maxReminderChars` 默认 16384，最低值由完整提示框和省略说明决定。计数在尚有未完成项时随 `assistant/message` 增长，在 `todo/write` 或 `todo-reminder` 入场时归零。被拒绝的步骤、已取消请求、隐藏工具不会生成清单提醒。
- `repeat-tool-reminder` 单独追踪当前 Agent 的直接调用。`thresholds` 默认 [3, 5, 8]，非空、互异、整数且至少为 2。`include`、`exclude` 和 `restartCountAfter` 各自默认空数组，按全名匹配，星号为通配符。优先处理成功的重置工具。未追踪的调用保持原序列，用户输入清零。只在命中阈值时提醒，详细提示的 `argumentsPreviewChars` 默认 500。
- [三方复跑](original-dsh.md#一张清单和两种提醒)证明指定消息顺序和恢复路径。Go 在预览边界切到一个代理对中间时会用替换字符。Go 解析对象时丢弃输入键顺序，对同一任务中多个未声明字段的报错按键排序。两端以安全整数作为配置上限。

## SDK 系统提示

`sdk-minimal` 在 `initialize` 时读取 `DSH_SYSTEM_PROMPT`，去掉首尾空白。未配置时使用 `You are a helpful software engineer assistant.`，空字符串表示不提供部署指令。第一个有效步骤在用户消息前登记 `system/message`，其 `source.sections` 将指令块关联到 `deployment:persona-prefix`。空提示使用空内容保留首节点。恢复后首个有效步骤按会话已有指令判断是否追加变更记录，替换与清空会各自写入对应通知。

`deepseek-flash` 将首轮系统文本放在 Messages 顶层 `system`，将后续更新放在对应 `user` wire turn 之后。`deepseek-v4-pro` 将这两类记录按会话顺序合并到顶层。手动压缩保留系统首节点，同时把它交给摘要请求。摘要成功后，下一次普通步骤会清空残留更新，并用 `source.reset: true` 的记录替换首节点。用户消息与系统事件在同一批次落盘。 [原版对照与复跑](labs/sdk-parity.md#16-系统提示路由投影与压缩重建)

启用目标工具时，系统消息在部署提示后加入顺序值 2400 的 `tool:goal` 片段。正常续跑只记文本变动的具名片段。替换说明和新文本分别由 `noticeIndex` 与 `contentIndex` 定位。恢复时省略目标工具插件会移除工具声明，历史提示仍参与投影。压缩后重建首节点时，按此时启用的片段生成系统消息。SDK 的活动工具目录按工具名排序，Flash 从历史恢复的延迟工具声明保留对应激活位置。 [目标提示实验](labs/sdk-parity.md#57-目标提示怎样跨重启更新)

## SDK 工具目录投影

进程间改变 `DSH_PROFILE` 或配置的工具后，恢复同一会话的下一条普通请求会记录 `request/header` 和 `developer/message`。请求头保存当前工具定义。工具变更按新增、移除的顺序记录，新增引用当前请求头的 `headerSeq`。两条事件在同一行提交，恢复重放会检查引用、工具名称和顺序。原有日志缺少匹配的更新时，投影使用最新的有效工具定义。

`deepseek-flash` 将可从历史激活的新增定义声明为 `defer_loading: true`。随对应用户或工具结果回填之后发送的 `tool_addition` 激活它们。移除工具会重建声明，并省略此前的激活记录。`deepseek-v4-pro` 和 Kimi 的已测 Messages 路由直接声明当前可用工具。开始新的请求序列时重置声明基线。摘要只携带所选历史前缀，若它省略了激活记录，发送最近请求头中的直接声明。工具执行仍由当前目录授权。 [原版对照与复跑](labs/sdk-parity.md#17-工具目录变更与路由投影)

带 `tool_addition` 的请求发送 `anthropic-beta: mid-conversation-tool-changes-2026-07-01`。同一请求使用 Files 引用时，先写 Files 标记，再用逗号追加工具变更标记。

## SDK 模型用量与输出上限

Messages 的 `message_start` 和 `message_delta` 按字段覆盖此前的用量值。四个可识别的计数接受非负安全整数。成功结算将 `inputTokens`、`outputTokens`、可选的缓存读写及其总量 `totalTokens` 写入 `assistant/message.usage`。输入只计非缓存部分，显式的缓存零值仍保留。识别到用量字段非法时，回合收到 `MALFORMED_RESPONSE` 错误。

Messages 返回 `max_tokens` 时，SDK 保留已交付的文本、推理和用量，移除全部工具调用及对应回放项。已有下一步上下文仍可执行，`turn/end` 保持 `max-tokens`。成功的 `/compact` 记录自己的 `compaction/summary.usage`，达到摘要上限则关闭压缩尝试并保留原历史。 [原版对照与复跑](labs/sdk-parity.md#18-模型用量和输出上限)

`usage <session>` 读取课程 SDK 时间线，输出已结束回合的 `{turn, tokenUsage?}` 数组。读取目录沿用 `DSH_STORE`，缺省时取 `DSH_HOME/lesson-sdk`。会话不存在时输出 `[]`，缺少存储配置时返回 `store_disabled`。命令可在写者仍在运行时读取，跳过未写完整的最后一行，完整损坏行返回 `session_corrupt`。读取过程不创建会话文件。

`tokenUsage` 使用原版回合尾部的字段 `uncachedInputTokens`、`outputTokens` 和 `totalTokens`。每次实际开始的普通模型尝试必须有可验证的用量和闭合的边界。遇到缺失、溢出或矛盾时省略该回合的 `tokenUsage`。缓存读写、推理及路由只有每笔尝试都有对应证据才汇总，明确报告的 0 原样保留。手动摘要的用量仍在 `compaction/summary.usage`。 [原版与双端规则](labs/sdk-parity.md#30-从持久事件核算整轮用量)

`usage --session <session>` 使用相同的只读目录规则，输出一个含 `uncachedInputTokens`、`outputTokens`、`cacheReadTokens`、`cacheWriteTokens` 的对象。未知会话与未报告用量的会话返回四个 0。已结束的回合和开放回合内已结算的尝试都可提供样本。助手结算首选最终消息的 `usage`，缺省时读取流里最后一条用量。失败尝试从流中取样，没有样本则跳过。缓存计数缺省为 0。相邻样本属于同一步时替换上一份，同一步的 `llm/retry-started` 关闭替换位置，重试上的样本另计。压缩摘要不会增加会话累计。完整日志出现非法计数或累计超出安全整数时返回 `session_corrupt`。 [原版与双端规则](labs/sdk-parity.md#31-会话累计用量与样本替换)

## SDK 助手流与失败尝试

`assistant/message.stream` 记录 Messages 响应中的原始分片。文本、推理和工具参数的连续分片可以合成一条记录，保留首个时间 `time0`、后续间隔 `dt` 和每个原始字符串。工具名称从首次出现的分片取得，签名保留在回放元数据。流中的区块索引由模型块的到达顺序决定。`usage` 和 `finish` 各有独立记录。

拒答和断流时先写 `assistant/attempt`，再结算步骤及回合。失败尝试没有表层变更，拒答前已报告的用量仍留在流中。主动关机中断已交付的非空文本或推理时，写带 `interrupted: true` 的 `assistant/message`。未派发的工具只出现在原始流中，下一次请求只回放已保留的内容。 [原版对照与复跑](labs/sdk-parity.md#19-助手流片段和失败尝试)

## SDK 请求错误与重试

Messages 的 HTTP、带内和网络错误会进入失败尝试及可终止回合的结构化错误。保留 `code`、可用的 HTTP `status` 和 `providerRetryAfterMs`，HTTP 与带内错误采用本地固定描述。服务端原文只在请求处理中用于区分错误类型和识别失效的 Files ID。

默认策略在同一步最多重试 5 次。可重试错误包括限流、服务端错误、连接或流传输失败、超时和空响应。退避遵循 10 秒以内的 `Retry-After`，缺省使用 500 毫秒起步、10% 抖动的指数退避。先提交 `assistant/attempt` 和 `llm/retry`，等待结束才写同一 ID 的 `llm/retry-started`。原有提示和工具权限沿用，关机可取消等待。换进程恢复时从已落盘的步骤继续接收新输入。 [原版对照与复跑](labs/sdk-parity.md#20-请求错误与同一步重试)

## SDK 上下文超限与自动压缩

模型报告 `CONTEXT_WINDOW_EXCEEDED` 时，SDK 先记录 `assistant/attempt`，随后为当前步骤至多尝试一次自动压缩。压缩开始和结束事件携带活动 `turn`，不带手动命令 ID。沿历史表层选择可替换的前缀，保留系统首节点和尾部，并保持工具调用与结果配对。摘要请求携带 `x-deepseek-harness-compact: 1`。

有用的摘要与检查点替换一并提交。SDK 从提交后的表层重建普通请求，刷新系统提示及被替换的工作目录快照，并在同一个步骤开启新请求序列。用户输入的准入记录和成功回合的 journal 各保留一份。自动压缩不产生 `llm/retry`。摘要失败且没有持久的表层替换时，结算原超限错误。重发仍然超限时保留已提交的替换，按再次收到的错误结束。 [原版对照与复跑](labs/sdk-parity.md#21-上下文超限与自动压缩)

## SDK 按令牌压力提前压缩

已有普通请求头时，在 `step/start` 前评估现有表层与工具定义。用最近一条助手结算前的表层，加上从原始流组装的助手内容和该请求头里的工具定义，得到当时的估价。相同请求头下，完整 provider 用量达到当时估价时，以 provider 用量为基准加上表层的有符号变化。流和最终写入的助手内容存在差异时，这个差值也会计入。没有完整用量、用量低于当时估价或使用不同请求头时，采用当前表层和工具定义的估价。压缩成功后重算，最多连续生成两份摘要。摘要在本步输入进入表层前提交，正式请求保留近期尾部及完整的工具调用和结果。 [原始回复与请求估价实验](labs/sdk-parity.md#34-从原始回复重建压缩基准)

阈值取窗口的 80% 与「窗口减去预留输出及 65,536 token 压缩余量」中的较小值。保留量默认为扣除预留输出后的 16%。可用十进制 `DSH_COMPACTION_THRESHOLD_RATIO` 和非负整数 `DSH_COMPACTION_RETAIN_TOKENS` 配置阈值比例和绝对保留量。

同一路由的摘要未成功时，仍可使用当前持久表层进入步骤。恢复后切换有容量信息的模型时按目标窗口计算压力，并用上一条成功路由生成摘要。达不到目标预算时以 `MODEL_SWITCH_COMPACTION_FAILED` 结束回合，步骤尚未开始且输入退回队首。下一次唤醒会重新选择并尝试该输入。 [原版对照与复跑](labs/sdk-parity.md#22-按令牌压力提前压缩)

`usage --pressure <session>` 从课程 SDK 日志只读投影 `pressureTokens`、`projectedTokens` 和 `contextWindow`。`pressureTokens` 取最近一次助手结算报告的提示侧用量，包含非缓存输入和缓存读写。调用未报告用量时，保留旧值。`projectedTokens` 在该样本上加入之后表层的结构估价变化，结果下限为 0。助手输出进入表层前先记录样本的基准，因此输出作为下一次输入的估算计入预测。`contextWindow` 独立读取最新的 `request/context`。没有样本或窗口时，对应字段省略。

摘要和裁剪把被替换的原始事件结构估价写入 `shadowedTokenCount`。相邻且范围一致的替换从累计结构估价中扣除该值，再加上替换消息的结构估价。缺少相邻声明的旧替换按原版规则不改变累计值。相邻声明的范围冲突时返回 `session_corrupt`。工具预算、路由相关图像价格和提前压缩阈值仍由实际请求的评估逻辑处理。 [上下文压力实验](labs/sdk-parity.md#32-上下文压力与压缩后的预测)

`usage --breakdown <session>` 从同一份快照返回 `systemTokens`、`toolsTokens`、`messageTokens`。工具估价取最新 `request/header` 的工具定义 JSON，空目录恢复为零。系统估价累计仍在表层的 `system/message`，包括按序号改写的首节点。相邻压缩声明让分类投影从明确列出的 `shadowedSeqs` 删除对应系统节点，并更新整体表层价格。压缩范围端点随表层位置排列，第一次摘要的事件编号可能大于第二次范围的终点编号。消息估价取表层价格减去系统估价，下限为零。空会话的三个字段都为零。 [上下文分类实验](labs/sdk-parity.md#33-把上下文拆成三个计数)

## SDK 工具结果裁剪

`sdk-minimal` 可设置 `DSH_TOOL_RESULT_PRUNER=1` 挂载裁剪器。默认工具结果合计超过 8,192 个 Unicode 码点时，保留首 4,096 个和末 1,024 个码点，以 `[... tool result middle pruned ...]` 标记被裁剪的中段。可用 `DSH_TOOL_PRUNE_THRESHOLD_CHARS`、`DSH_TOOL_PRUNE_HEAD_CHARS` 和 `DSH_TOOL_PRUNE_TAIL_CHARS` 指定三项预算。头尾和标记总长必须在阈值内。图片块、卸载位置、调用 ID、步骤、错误和元数据沿用原记录。

超过请求压力阈值时，先裁剪，再衡量是否还需要摘要。收到 provider 超限时，先裁剪，再尝试摘要。如果摘要失败但已有裁剪持久化，仍可从折叠后的表层在同一步重发一次。

每处裁剪将 `compaction/prune` 与替换型 `tool/result` 写入 `events.jsonl` 的同一行。两条事件都引用被替换的原始结果，`shadowedTokenCount` 记录原结果的结构估价。恢复验证来源和替换内容，用新结果开启模型请求序列。成功回合文件仍含工具原结果。 [原版对照与复跑](labs/sdk-parity.md#23-裁剪工具结果)

## SDK 目标与自动回合

同时启用 `commands`、`goal` 和 `command-goal` 时，`session/query` 识别 `/goal` 和 `/目标`。不带参数时读取状态。目标可创建、编辑、暂停、恢复和清除。`goal-round-driver` 根据当前会话的目标授权排自动回合。`tool-goal` 向模型提供 `get_goal`、`create_goal` 与 `update_goal`。`goal.defaultMaxGoalRounds` 默认是 256，各目标可有自己的上限。

变更追加版本为 1 的 `goal/change`。创建分配 ID 并从修订号 1 开始，同一目标的变更递增修订号。清除记录引用和时间。自动回合的 `user/message.source` 携带 `kind: goal`、`goalId`、`revision` 和 `round`。首个步骤成功追加后才计入已启动的轮次。恢复折叠这些事件得到目标与轮次，并将进程内调度授权置为 `disarmed`。显式 `/goal resume` 才重新授予自动调度权限。

创建和恢复立即返回命令回执。自动回合达到上限后将目标记为 `blocked`，原查询以 `error` 和最后一次正文结算。当前自动回合用正确引用完成目标时，工具结果之后送入收尾消息，原查询以 `completed` 和收尾正文结算。已过期的引用返回工具错误。 [原版对照与复跑](labs/sdk-parity.md#54-目标怎样自动推进及恢复)

查询以创建或恢复时的目标 ID 观察首个终态。清除后已发出的模型请求可以完成，旧查询以 `aborted` 结算。宿主主动暂停会取消当前运行并以 `aborted` 结算，`turn/end` 的取消来源是 `user`。模型遇到 `max_tokens` 时撤回自动授权，目标仍为 `active`，查询以 `error` 结算并保留已返回正文。 [原版对照与复跑](labs/sdk-parity.md#55-目标被清除或暂停时怎样结算查询)

`create_goal` 与 `update_goal` 的 `edit`、`pause`、`resume` 需要顶层用户输入的授权。`complete` 和 `blocked` 还允许由目标 ID、修订号和轮次一致的自动回合发起。入参形状可识别后先检查调用方权限，再验证提交引用。自动回合申报 `blocked` 时必须提供具体原因并达到 `blockedAfterConsecutiveRounds`。达到门槛并提交后写入 `model-reported`，工具回填之后送入 `<goal_blocked>` 收尾上下文。 [原版对照与复跑](labs/sdk-parity.md#56-目标工具怎样区分人的指令与自动回合)

创建和编辑目标的命令可以带图片。图片和引用说明按此顺序组成一条 `source.kind: user` 的普通消息，进入下一回合队列。带图编辑先回执目标变更，其查询完成通知等待这条输入结算。模型请求报错时，完成通知为 `error`，已持久化的目标修改仍可读取。其他目标控制命令附带图片时返回命令错误。 [目标附件实验](labs/sdk-parity.md#58-目标附件怎样影响查询结算)

## SDK 计划模式与评审

同时启用 `commands` 和含 `section` 的 `plan-mode` 时，`session/query` 识别 `/plan` 与 `/计划`。空闲时追加 `plan/mode {active}` 并回执。回合中先保存进程内的选择，在下一步装配请求前应用。恢复折叠已提交事件，恢复最近的模式和曾经启用的事实。首次启用后加上 `plan:policy` 与 `plan:status`，顺序值分别为 500 和 501。退出的状态片段不生成普通替换说明，`exit_plan_mode` 仍在工具目录。 [模式实验](labs/sdk-parity.md#59-计划模式何时进入下一步)

`/plan` 后的正文及附件按图片在前、文字在后组成普通用户输入，排入 `next-step`。空闲时，它能单独唤醒会话并成为首步输入。新一轮的普通提示继续经 `next-turn` 排队。`/plan off` 附带图片会返回命令错误。 [原版命令](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L276)

SDK 的计划查询有独立命令回执。带输入的查询等待会话空闲，最终正文可来自同一运行中随后处理的普通提示。恢复时用会话日志验证并认领已落盘的待处理输入。只恢复且尚未提交新提示时不会发模型请求。 [计划输入实验](labs/sdk-parity.md#63-空闲计划怎样唤醒并认领输入)

首步开始准备时固定该步认领的输入和计划工具视图。准备途中选择的新模式可以在 `step/start` 前落盘，同时在首份请求追加切换说明。后来排入的计划正文和更新后的系统片段及工具从下一步起入模。忙时切换的说明是步骤贡献的 `plan-mode` 消息，空闲切换的说明仍随 `next-step` 入队。 [首步认领实验](labs/sdk-parity.md#64-普通提示回执后的计划怎样影响首步)

`exit_plan_mode` 在活动模式下接收以一级标题开头的 Markdown。启用 `user-questions` 且宿主声明 `capabilities.userQuestions` 时，原 Markdown 随 `user-question/ask` 的 `detail` 发送，`intent` 携带评审类型、批准标签和工具调用 ID。批准后回填工具结果，在同一回合下一步安静地提交退出。修改意见随 `PLAN_REVISION_REQUESTED` 回到模型。关闭评审写成功的工具结果并结束回合，计划模式仍然开启。SDK 成功记录可以以一组按工具调用顺序结算的工具结果收尾。 [评审实验](labs/sdk-parity.md#60-计划评审怎样决定回合走向)

工具批次请求结束回合时，运行时先检查下一步是否已有待认领输入。队列为空即结束。有待认领输入时，同一回合可以继续处理它，原先的工具结果保留在新请求中。两条计划查询分别按已接纳的输入跟踪，各自收到回合结算和最后一次模型答复。 [评审期间的输入实验](labs/sdk-parity.md#61-关闭评审后怎样处理已排队的输入)

参数缺失或标题格式无效时返回 `INVALID_ARGS`，工具仍可见而模式已经关闭时返回 `PLAN_NOT_ACTIVE`。缺少提问服务和没有宿主接单时，分别返回 `TOOL_CONTEXT_UNAVAILABLE` 和 `NO_PROVIDER`。有效标题使用原版的空白字符规则。宿主拿到的 Markdown 保持提交时的原文。 [评审错误实验](labs/sdk-parity.md#62-评审请求在哪一层被拒绝)

## SDK 共享任务板

[启用配置](../examples/team.patch.yml)同时装配 `agent-team` 与 `tool-agent-team`。前者识别 `defaultEnabled` 和正整数 `maxTasks`，缺省为关闭和 256。后者在允许使用时提供 `team:policy` 及四个工具。个人 `todo` 快照和任务板相互独立。在线委派共享当前根，单独继承历史不会接管旧板。恢复已有会话不补套新的启动默认值。

- `team_task_create` 要求非空的 `subject` 和 `description`，去首尾空白后分别最多 200、16384 个 UTF-16 单位。可指定 `blocked_by` 和 `write_scopes`。新卡从 `task-1` 和第 1 版开始。删除占用过的编号不会回收，容量只计未删除任务。
- `team_task_get` 按 `task_id` 返回一张卡。`team_task_list` 隐藏已删除卡，按顺序筛选 `status`、`owner`、`unowned`、`ready` 后处理偏移量 `cursor` 和每页 `limit`。页长缺省 50，范围 1 到 100。`owner` 与 `unowned` 不能同时传，末页省略 `nextCursor`。`ready` 只对所有前置均完成的待办卡为真。`writeScopeWarnings` 只提示重叠，不给文件加锁。
- `team_task_update` 带 `task_id`、`expected_revision` 和 `action`。先比版本，再查删除和权限。`claim` 只认领就绪卡，`release` 清除归属，`complete` 保留归属，`reopen` 回到无人待办。`edit` 更新文字或声明范围，`set_dependencies` 替换依赖。以上除认领外及 `delete` 均须负责人或根。`reassign` 只允许根操作，传目标时要解析到有效成员，省略则收回任务。仍被依赖时不能删除。
- 根追加 `team/mode` 的 `enabled`，或 `team/task` 的 `version=2`、`teamId`、`task` 完整快照。任务版本 `revision` 逐次加一，和事件结构版本无关。重放按所属团队、版本和依赖图校验，损坏会阻止继续改写。历史缓存、运行时热切换与原版刷盘失败窗口未完全复刻。

## SDK 独立命令与后台作业

[独立命令配置](../examples/jobs.patch.yml)停用持久终端，插入单次 Bash 执行器、环境、`tool-bash` 和 `tool-jobs`，默认示例用安静通知。每次命令都从当前会话目录或显式 `workdir` 启动，不能通过工作目录放宽沙箱根。命令的参数、输出和作业标签可能进入会话记录。实验只用虚构数据，启动环境只带常用基础变量和宿主重建的会话变量。环境筛选不能限制有文件或网络访问权的命令读取其他内容。

| 输入 | 接受后负责什么 | 需要检查的边界 |
| --- | --- | --- |
| `bash` 的 `command`、`description`、可选 `workdir` 和 `timeoutMs` | 允许移交时预登记一条命令。普通返回给出独立输出与退出信息，移交时交付已采样前缀与原编号 | 名额已满时退回前台，到期停止。调用取消不应转后台。显式 `run_in_background` 要求有控制器和名额 |
| `job_list` | 列出该所有者的后台记录，包括已结束的 | 前台命令未脱离时不可见。不消费输出 |
| `job_output` 的 `job_id`、`wait` 和 `timeout_ms` | 返回本次增量、可能的丢失提示和最新状态。结束等待并不终止作业 | 上限只约束本次等待。用户的下一步输入可提前结束等待。已交付的内联通知不重复送出 |
| `job_kill` 的 `job_id` 和可选 `reason` | 请求停止进程组，直接命令与输出收束后写作业终态 | 同进程跨会话拒绝，重开进程查不到旧编号。已经结束的命令报告原状态 |

`jobs` 的 `maxConcurrentJobsPerOwner` 按活动状态计数，`pumpPollMs` 控制采样间隔，`retainBytes` 约束未读队列。课程消费后直接释放已读块，`settledRetainBytes` 未接宿主观察接口。独立命令每个通道使用各自的 `maxOutputBytes` 和 `maxSpillBytes`，前者控制内存尾部，后者限制完整流文件。`tool-jobs` 的 `waitTimeoutMs` 不能大于 `maxWaitTimeoutMs`。`completionDelivery` 可取 `quiet` 或 `wakeup`，`maxConsecutiveWakes` 约束连续唤醒，`inlineOutputBytes` 针对整条通知。

[作业停止](original-dsh.md#主进程退出之后的清理)后，直接命令的终态不会取消进程组的宽限期。两端先请求正常退出，期限届满才强制停止仍可观察的组。确认消失后不再使用原编号。关闭注册表会等待已发起的清理，强停后的退出观察另有约一秒的上限。\n\nGo 的同步启动与 TS 的异步进程准备仍有时序差别。服务正常关闭时清理自身登记的进程，重开时只重放已经写入的会话内容。测试没有模拟操作系统崩溃、主动逃离进程组或其他平台上的全量进程树。

## SDK 工具截止与计时器

`tool-fs-search.timeoutMs` 声明 `glob` 和 `grep` 的调用预算。[超时策略](../examples/timeout.patch.yml)以 `timeout-policy` 标识装入 `@deepseek-ai/dsh-tool-call-timeout-policy`。未安装时预算不自行创建计时器。安装时在执行阶段使用派生信号，只在本次到期最先发生时改写为 `ToolTimeoutError` 与 `TOOL_TIMEOUT`。不提前放弃底层执行，等待其释放子进程、管道等资源。执行前的检查与后续监听器仍持有原调用上下文。工具自己定义的等待上限与前台转后台有各自的语义。

作业的轮询与停止宽限属于单个作业的计时器作用域。`Close` 或 `dispose` 结束后不再接受新的触发，待处理的读取会收到终止原因。已经开始的回调可能仍在运行，Go 的作业服务在取锁以后复核状态。该实现提供一次和周期回调、可取消等待、迭代取时、节流与防抖，未实现整个 Cordis 宿主。

## SDK MCP 工具和资源

[示例配置](../examples/mcp.patch.yml)在宿主里插入 `@deepseek-ai/dsh-mcp-client`，配置来自操作员。同一宿主下 `serverName` 由 1–32 位英文字母、数字、下划线和连字符组成，必须唯一。每个服务协商一次协议并同步工具，关闭宿主时回收。标准流按命令和参数直接启动。HTTP 指向明确配置的 HTTPS 或本机回环地址，拒绝自动跨地址跳转。TLS 部署未包含在回环验收里。

- 默认立即发布。`toolLoading: on-demand` 先发布加载器与简短目录，按原名整批验证，同一 Agent 的下一步才获得新定义。恢复日志不恢复内存里的加载记录。`mcp-resources` 可以单独关闭，不影响服务本身的工具。
- 公开名称和远端原名分别保存。远端约束随工具定义发给模型，普通 MCP 工具参数交给服务判断。内置资源工具和加载器由宿主检查入参。成功的结构化返回值受输出声明约束，远端拒绝单独归类。
- 资源查询同一游标返回相同页时停止追加。64 页仍有续页则失败，错误不返回部分清单。`blob` 字符串只在模型视图里转成大小说明。工具输出中的音频和内嵌资源显示诊断，图片结果的完整附件准入仍未接通。
- 每次请求使用自己的 `toolCallTimeoutMs`，默认 60 秒。工具请求因旧 HTTP 会话被明确拒绝时，只允许在下一代仍提供同名工具的情况下补发一次。普通网络错误和资源请求不自动重发。业务侧仍需设计幂等策略。
- 本课程的标准流采用显式环境白名单。附加环境或请求头可用 `${env:变量名}` 引用已设置的环境变量，展开值不进入工具定义。不要在配置、命令行参数、URL 或服务说明里写凭据。不要把原始服务响应当作可信指令。已知凭据的诊断替换并不能自动发现任意正文中的隐私。与上游的凭据服务、OAuth 和通用插件生命周期仍有差别。

## SDK 网页工具

[抓取配置](../examples/web.patch.yml)加载 `web`、`web-fetch-http` 和 `tool-web`。只有普通抓取，没有搜索。`status-only` 不发布这两种工具。工具参数分别为 `web_fetch({url})` 和 `web_search({queries})`。回放使用 `tool:web_search` 与 `tool:web_fetch` 两个系统段落，顺序为 2000 和 2100。工具只读取模型发出的参数，不能改写服务配置。

| 配置 | 行为 |
| --- | --- |
| `web.fetchProvider`、`web.searchProvider` | 显式指定优先于 `DSH_WEB_FETCH_PROVIDER` 与 `DSH_WEB_SEARCH_PROVIDER`。未指定搜索时，DeepSeek 模型路线优先原生搜索。无唯一选择时返回结构化错误 |
| `web-fetch-http` | `http` 路由每跳比较源。默认 5 次跳转、30 秒、5,000,000 字节、解码后 100,000 个 UTF-16 单位。声明长度超限拒绝，未知长度流确认有多余字节再截断 |
| `web-search-deepseek` | `deepseek-official` 对选定 `baseURL` 追加 `/messages`。解析原生搜索结果块和文本引文，不把模型回答冒充来源 |
| `web-deepseek-api` | `deepseek-search-api` 与 `deepseek-fetch-api` 分别对 `searchBaseURL`、`fetchBaseURL` 追加 `/search`、`/fetch`。搜索默认每秒 5 次，单次取 `count` 与工具上限较小者 |
| `tool-web` | `search`、`fetch` 独立开关。默认 10 词、10 条来源、800 个摘要单位、200,000 个抓取输出单位。两个工具的 30 秒执行预算要求安装 [timeout-policy](../examples/timeout.patch.yml)，与传输层的期限分别处理 |

课程的网络授权由启动者提供。`DSH_WEB_ALLOWED_ORIGINS` 只授权网站读取，`DSH_WEB_API_ORIGINS` 只授权搜索或抓取服务接收提供方凭据。每项为用逗号分开的完整源，例如 `https://shop.example`。没有通配符，默认都不授权。服务需用 HTTPS，明确授权的回环 IP 可用 HTTP 做实验。用可信任的受控站点做测试，源清单不能替代操作系统的网络隔离。

配置只接受环境变量引用，默认读取 `DEEPSEEK_API_KEY`。自定义引用限定在 `DSH_WEB_…_API_KEY` 范围。仅启动者设置 `DSH_WEB_SEND_QUESTION=1` 且 `sendOriginalQuestion` 为真时，专用搜索才附带当次用户问题的有限文本。网址、检索词和成功返回的外部资料会成为模型上下文的一部分，可能保存在会话中。不要使用私人链接和真实文档做公开夹具。

普通 GET 保留 HTTP 状态，错误正文替换为固定提示。服务端失败不回显响应正文或请求头。超过文本预算时保留完整码点。专用服务 JSON 响应另有 8 MiB 上限。与原版不同的授权、错误展示、账户路线和 HTML 格式边界见[对齐说明](original-dsh.md#网页搜索与抓取的三方对照)。

## SDK 会话标题

原生 V4 的 `session-title` 默认启用。`fallbackMaxWords`、`fallbackMaxBytes`、`maxTitleBytes` 默认分别为 5、40、80，配置为正整数，回退字节上限不能大于最终标题上限。`disabled: true` 关闭标题观察。只认来源为 `user` 的可见人类输入。清掉控制序列，折叠空白，截词后在 UTF-8 字符边界截断，再去尾空白。`session/title` 包含 `title`、`messageSeqs` 和 `source`。本地类型为 `fallback`，模型类型为 `provider` 且记录提供方与模型。标题事件不进入模型的对话历史。

显式插入 [session-title-llm](../examples/title.patch.yml) 才能发出第二次模型请求。只使用根会话第一个新鲜的合格输入。请求跟随当前主路由，或成对指定 `provider` 与 `model`。目前辅助调用仅接入 `deepseek-official` 的 Messages 适配器，测试模型允许关闭推理。输入是原生序号和原文的 JSON 数组，前置说明也计入 `maxInputBytes`。预算通过后才追加 `session/title-llm-request` 并发起独立请求。这里会留下原始文字，发布材料请使用合成输入。主请求和 `session/wait` 不等标题返回，关机取消未完调用。

正常结束且无工具块时解析首个非空行，去整行强调并受 `maxTitleBytes` 限制。超时、超限、空标题、工具调用和过期结果不会覆盖旧值。恢复只折叠历史。当前实现以主请求边界为写入点，未复刻插件激活期间、手动命名或多提供方热更的完整服务生命周期。

## SDK 模型请求扩展

模型正常的 `messages` 与可选扩展是三个独立的数据范围。宿主通过 `DSH_LOG_ALLOWED_ORIGINS` 允许日志，通过 `DSH_PACKAGES_ALLOWED_ORIGINS` 允许清单。默认为空。每项是逗号分隔的完整源，含协议、主机和必要端口，不能含路径、查询或通配符。模型请求禁止重定向。授权会作用于该原生 SDK 会话发往匹配端点的主调用、压缩及辅助调用。会话日志可能包含启动目录、输入、附件元数据、工具结果与历史，不能把日志权限理解为只允许本次提示。课程实验在临时环境内仅允许回环模型的随机端口。

- `session-log-deepseek` 和 `plugin-package-inventory-deepseek` 都接受 `disabled` 或 `config.enabled`。未获宿主授权时配置不能打开外发。后者在关闭但仍加载时可列于启用中的清单。模块身份来自已知配置的对应接口，省略未安装的 npm 版本。清单字段为 `dsh_plugin_packages`，版本 1。
- `dsh_session_log` 版本 1，`sessionFormatVersion` 为 4。`maxBytes` 默认 8388608。每次从已确认序号加一开始，选择完整字段能容纳的最长连续前缀。没有合适事件时省略该字段。`session-log-deepseek/delivery-accepted` 在 HTTP 成功后、读取模型流之前追加，`throughSeq` 保留所属原生会话的零基序号。
- 恢复只折叠本会话、本格式的有效确认，取最大进度。发生缺口或不可能的确认时停止该次进程内的日志交付。发送和落盘之间发生崩溃可能重复投递。扩展不能提供恰好一次语义。

## SDK 多层委派

`subagent.config.maxDepth` 未设置时共享上限为 1，根在第 0 层。工具 `tool-subagent` 与 `tool-subagent-fork` 可以指定自己的 `maxDepth`，整数零表示禁止新委派，`provider-managed` 交给提供方处理。两者都不改变整棵树的 `maxActiveSubagents`。宿主对工具授权和递归层数分别检查。示例见[两层配置](../examples/nested.patch.yml)。

- `subagent/catalog.name` 只存局部名。激活结果、发信地址和清单使用斜线分隔的完整路径。根的名字是 `lead`，直接孩子不带根前缀。`parentSessionId` 和持久头 `parentSession` 始终指直接父级。已知会话才能被定位，工具输入不会被当作文件路径。
- 按同级登记顺序先序遍历，不可达记录不展开。目录查询不启动子任务，不申请写者租约，不修日志。遇到损坏的内部行显示 `corrupt`，找不到有效会话头显示 `unavailable`。课程处理有名 V4 本地成员，启动时从目录重建可达索引，未实现查询服务全部匿名和外部条目。
- 创建与重新激活共用根名额计数，给忙碌成员投递不另占名额。祖先可以请求中断在线后代。`subagent.finished` 保留真实父子关系，最终回答只通知仍在线的直接父级。根收到生命周期事件也不会冒领孙任务的回答。
- 分叉可带入父身份与父目录。`session/end-seed` 的 `data.inherited=true` 界定复制的历史。同段重复声明身份时课程拒绝接管。会话交付用继承行数作为 `seedLength`，普通重开与压力检查不能改写。

## 会话查询的本地入口

[Go 查询命令](../go/cmd/query/main.go)和 [TS 查询命令](../ts/query-cli.ts) 适配原版 `SessionQuery` 服务，独立于 SDK 的 `session/query` 命令分发。`--demo` 只在内存中打开合成样本。指定 `--root` 时传入由使用者选定的 V4 会话根，目录下依次是工作区、编码后的会话标识、`session.v4.jsonl`。对压缩目录加 `--compression zstd`。两种入口互斥，不从家目录推断路径。每行发送一个 JSON 对象，只使用本机标准输入和输出。

```json
{"method":"searchEvents","params":{"sessionId":"alpha","query":"apple","limit":2}}
```

每行回复 `result` 或 `error`，错误码以 `SESSION_QUERY_` 开头。课程命令把原版的未定义结果表示为 `null`，批量标题的失败原因只转交错误码。命令不会为原始日志申请写锁或保存恢复行。持久来源按当前 V4 格式读取，旧格式迁移由 SDK 负责。原版可选服务重绑、全部格式验证器、并发写入中的跨文件一致快照与所有异常压缩帧尚未等价验证。

| 家族 | 参数与返回 |
| --- | --- |
| `listSessions`、`filterSessions`、`traceSession` | 前两个返回逻辑记录。筛选接收 `filters`，按 `id`、`created-at`、`parent`、`cwd` 或 `availability` 约束。追踪用 `sessionId`，缺失上级保留部分路径，环报错 |
| `readSession`、`readSurface`、`listEvents`、`filterEvents` | 指定 `sessionId`，分别读取物理顺序、当前顺序、元数据和非空语义文档。后者接受 `type`、`surface`、`time`、`seq` 和字面 `text` 筛选 |
| `readEvent`、`traceEvent` | 指定 `sessionId` 与 `seq`。前者另接收 `before` 和 `after`，默认每侧最多 50 条。后者区分替换、直接来源与直接派生 |
| `readTitle`、`readTitleSnapshot`、`readTitleSnapshots` | 单条按 `sessionId`，批量按 `sessionIds` 首次出现顺序去重。查不到或损坏的项单独失败 |
| `searchEvents`、`searchSessions` | 必须有非空 `query`。前者再给 `sessionId` 和可选 `filters`，后者用 `sessionFilters` 和 `eventFilters`。事件元数据条件不接受 `text`。默认页长 20、上限 100、片段 240 个码点。下一页把 `nextCursor` 传回同一实例的 `cursor` |
| `publishLive`、`releaseLive` | 课程宿主的测试接口，分别装入一份独立的 `header` 与 `events` 副本，或按 `sessionId` 移除。原版实验直接使用会话服务登记数据 |

默认 `--open-at first-search`，另可指定 `startup` 或 `never`。禁用搜索后，读取与精确过滤仍能使用。`--index` 默认为内存。选择本地文件时仅使用私有真实目录下独立的 `.db`、`.sqlite` 或 `.sqlite3`，新文件权限为 0600。已有非空文件必须通过课程格式标志和版本检查。不要指向原版索引。磁盘索引保留提问、工具输入等可检索内容，读取原始事件还可能得到推理、附件及路径。只用有权查看的来源，避免把任何真实记录、输出或派生文件加入版本库。

## SDK 的两种 PowerShell 工具

最小 SDK 在 Windows 选 `terminal-pwsh`、`persistent-pwsh`，在 Unix 选 Bash。终端服务仍是 `terminal-bash` 插件，`shellDialect: pwsh` 选择命令解释器。配置项替换整行插件参数，启用状态独立保存。课程每次选择一种持久工具。工具和终端的方言、`backendType` 要匹配，否则执行时回填 `NO_BACKEND`。模型参数只有非空字符串 `command`，首次调用才启动，当前会话结束、解释器退出或命令超时将丢弃该终端。

[持久模式](../examples/pwsh.patch.yml)使用无个人启动脚本的交互终端。初始化需要受控提示证据。命令中的回车去掉，换行与引号按一层 PowerShell 字符串规则编码。每次调用只写一次脚本，后续轮询只收集结果。非零退出在正文后单列 `[exit code: N]`。正常退出码零省略。只移除一层末尾换行，字符预算使用 UTF-16。整个 shell 退出时单列退出状态及重开说明。超时后下次从当前工作区重新启动，进程状态不会从会话日志恢复。

[独立模式](../examples/pwsh-jobs.patch.yml)要求 `description` 与 `command`，支持 `workdir`、`timeoutMs`、`run_in_background` 和已授权的沙箱升级。通过独立的非交互进程执行，标准输出与错误流分开。沿用作业的名额、等待、所有者和一次领取规则，类型为 `pwsh`。课程不在缺少对应系统沙箱时退回无限制运行。

课程在子进程内关闭默认交互历史保存，清除可能覆盖受控提示的变量。真实工具仍对工作区有当前授权范围内的影响。安装的解释器、登录脚本、外部命令和日志各有自己的数据边界。

## 宿主命令入口

[命令配置](../examples/commands.patch.yml)在两个 profile 下均可解析。`sdk-minimal` 不增加远端方法。`session/prompt` 始终接收提示。`session/query` 只把已注册、身份正确并且满足形状的 `compact`、`permission`、`goal` 和 `plan` 交给命令服务。原始命令不识别中文名字，SDK 适配器可以解析中文别名。别名受实际命令身份限制。`/feedback` 和 `/export` 作为 SDK 文字仍可能传给模型。

课程的 `lesson-controller` 需要明确的 `DSH_HOME`，与 `DSH_STORE` 互斥。以下本地 JSON 方法用于练习原生服务。它们不属于原版 SDK 的 16 个消息名称。

| 方法 | 输入 | 结果 |
| --- | --- | --- |
| `commands/list` | `sessionId` | 打开目标会话并列出已启用的描述，按名称排序。未装配命令时返回空数组 |
| `commands/execute` | `sessionId`、`line`，可选 `attachments` 数组 | 语法或名称不匹配时返回 `null`。匹配后返回 `{commandId,result}`。本入口没有 `session.query.completed` |
| `session-feedback/record` | `sessionId`，可选字符串 `text` 和 `category` | 只访问已打开的会话，记录成功返回 `{ok:true,value:{recorded:true}}`，没有目标时返回 `session-not-found` |

命令目录选择依赖 [Go 的装配](../go/cmd/dsh/sdk_model_catalog.go)和 [TS 的装配](../ts/sdk-model-catalog.ts)。`commands` 与相应处理器同时启用。`/permission` 还需要权限预设和相关策略。默认示例不启用权限切换。表单分类限定为 `task-result`、`instruction-following`、`product-interaction`、`service-stability`、`resource-cost`、`security-privacy-permission`、`other`。原生命令图片采用 SDK 编码块形状，仅目标和计划允许提交。不接受未验证的暂存文件收据。

`command/run` 和 `command/done` 用同一编号配对。`/feedback` 省略启动参数，成功时仍有一条包含正文的 `feedback/record`，回执去掉身份信息。日志、备份和完整导出均应按含私密信息的文件处理。`/export` 只确认请求，不允许任意客户端路径。

## 会话的两种离线导出

[第 143–151 章](../book/143-viewblocks.md)复用 V4 读取器。Go 在 `go` 目录执行 `go run ./cmd/export`，TS 在构建后从仓库根目录执行 `node dist/ts/export-cli.js`。参数如下。

| 参数 | 语义 |
| --- | --- |
| `--demo` | 用固定的合成会话 alpha，不能混入实际存储目录、编号、路径显示或其他压缩格式 |
| `--root` 和 `--id` | 只在显式提供的 sessions 目录读取对应会话，`--compression` 可选 `none` 或 `zstd` |
| `--format markdown` | 默认输出。只取可见内容、工具和标题，`--include-path` 显式加入源文件位置 |
| `--format zip` | 写 `session.v4.jsonl`。`--descendants` 只带委派后代，`--level` 取 0–9。`--attachment-home` 指定包含 attachments 的根目录。缺失引用写入 `attachments-missing.txt`，传输或校验失败则中断 |
| `--out` | 只允许新文件。先写同目录私有临时文件，再用硬链接创建目标项。文件系统不支持时返回失败 |
| `--serve` | 与文件输出及单个会话编号互斥。在回环地址随机端口使用 GET 或 HEAD，输出端口，标准输入关闭后退出 |

本地 HTTP 需要 `X-DSH-Lesson: local`，拒绝带 Origin 和标记为跨站的请求。仅适用于可信任的本机进程，固定请求头不承担身份认证。`/api/session.markdown?sessionId=alpha` 和 `/api/session.export?sessionId=alpha&includeDescendants=true` 各自返回 Markdown 与 ZIP。HEAD 只检查请求与根快照。开始流式发送后若损坏会中断连接。SDK 不自动添加导出方法，`/export` 命令只向网页宿主表达意图。

离线读取不会替运行中的 SDK 强制写盘。嵌入的服务可提供显式写盘回调。原始归档能包含工作目录、消息、反馈、工具参数与附件，Markdown 中也可能有个人文字和未受信任的标记。两种结果均需在本地审核，不能当作脱敏记录直接公开。

## SDK 程序化工具调用

以[只读补丁](../examples/ptc.patch.yml)关闭 `tool-registry-native` 并装配 `ptc-runtime` 与 `tool-registry-ptc`。模型只收到 `run_code`，`code` 和非空 `description` 必填。系统提示的 `tools:ptc-only`、`tools:sdk` 解释入口和当前步骤的声明。调用范围在这一步固定。默认保持作用域，`per-call` 使用独立函数，`vm-script` 可启用 `scriptPersistence`。课程支持常用的可擦除类型和顶层等待，显式 `inspect` 产生输出。

默认时长 120000 毫秒，上限 600000 毫秒，默认与显式值都取部署上界以内的值。程序内次数取 `floor(实际毫秒 / 60000 × maxSubCallsPerMinute)`，默认每分钟 1024 次、同时最多 10 个。超额拒绝不会生成新的工具启动事件。宿主接收的每个批次按既有执行规则调度并按序结算。参数要能无损传输。正常读文件可用 `lines[0].text` 计算，展示使用预览。读图交付已登记的附件，不提供程序直接访问本机文件的途径。

外层 `tool/call` 与 `tool/result` 之间，`tool/ptc-dispatch-start` 和 `tool/ptc-dispatch` 用 `rootCallId`、`parentCallId`、`subCallId` 关联。内部编号形如 `total:ptc:1`。子记录供审计和导出，恢复时不把它们转为独立模型结果。外层成功结果可有相邻文字块或图文，输出按 JSON 字节计费，截断时保留前缀并单列说明。硬中断和关闭释放课程解释器，重启不重放代码。完整日志可含原始程序、工具参数和主机路径，不能作为公开示例直接提交。

## SDK 工作流与子报告

[显式补丁](../examples/workflow.patch.yml)装入子会话服务、脚本引擎、工作流工具和作业控制。模型以 `workflow` 调用，必需 `script` 与 `meta`，可提供 `args` 和 `run_in_background`。名称与说明先验类型，再验结构、内容和语法。启动前拒绝不写运行事件。课程只允许已装入的子会话与模型路由，解释器不直接接触宿主文件和环境。

顶层执行按 `tool-workflow/run-start`、零或多对 `agent-start` 与 `agent-end`、`run-end` 记录。事件用 `runId` 联系一次运行，`seq` 联系一个成员，`childId` 关联目录。默认总额 1000，单次列表最多 4096 项，同步片段默认 5000 毫秒。子任务由调用者取回结果。普通文本、经过 `structured_output` 提交的对象和未完成的 `null` 分别处理。结构约束在启动前审核，交回的值在工具内再次核对。嵌套提交还要等待外层结果成功。调用编号作为不透明文本传递。

`run_code` 内执行工作流使用成对子调用事件，不额外写一条顶层工作流。前台返回对象含 `kind`、`runId`、`agentsStarted`、`result`，后台含 `kind`、`runId`、`jobId`。展示用 JSON 默认最多 50000 个 UTF-16 码元。后台控制复用 `job/registered`、`job/settled`、所有者校验、领取与取消。通知内联预算单独按字节计算。完成后正文只交付一次，重复读取仍可见终态。

## 作业的查看与领取

宿主内部的 `ReadAt` / `readAt` 用单独的字节位置读取整个相交的输出块。结果给出 `chunks`、`next` 和 `lossy`。单个块的 `at` 在整个输出流中定位，`gapBefore` 表示来源或裁剪造成的局部缺口。观察接口不推进模型读取位置。工作流的阶段、日志和成员状态走 `log` 通道，不拼入模型的报价。

`registered` 是第一个通知，初始进度和初始块可随登记一起可见。`progress` 更新一行状态。`output` 告诉查看者流的终点，正文另读。`stopping` 期间尚不能移除。结算后释放等待者，`settled` 携带原因和是否有活跃等待者，再发一次 `output`。手动移除或服务退出发布 `removed`。这些是进程内事件，SDK 持久化仍按 `job/registered` 与 `job/settled` 处理。

## 域与两种 JSON 介质

`storage` 为宿主进程内服务，不向模型增加文件命令。用一个实例按域名路由到后端。打开前占名，失败关闭并归还，持有期间同名重复申请报 `already-open`。只读已提交状态，写入、更新、批量删除和全局值更新在每个域内排队。原版用 schema 读取存档，Go 以 `json.RawMessage` 和读入时的验证函数处理，TS 支持解析器。全局未写入用 `null` 表示。Go 枚举键排序，原版和 TS 依映射迭代次序。观察者不应把枚举顺序当作提交顺序。

整表文件是 `<域>.json`，包含 `unit.name`、`unit.version`、`global` 和 `tables`。分文件是 `<域>/<表>/<键>.json` 及 `<域>/global.json`，各存 `version` 与 `record`。已存在的声明表目录或全局文件可阻止重复迁移。首次从整表引导时只读兼容版本的声明表，跳过全局槽并保留旧文件。课程额外拒绝路径不安全的旧键。分文件的坏外层跳过读取，类型约束失败可选备份后跳过，备份同分钟重名时课程追加序号。

同目录临时文件先同步再替换，权限在支持 POSIX 的主机上取 `0600`，新目录取 `0700`。单文件替换后目录同步不确定或批量删除恢复失败时，课程端拒绝继续使用这个句柄。删除按键首次出现次序发通知，通知前提交整批。一次失败回滚、进程崩溃和多进程写竞争各有不同故障窗口。分文件迁移和删除都没有跨文件崩溃事务。宿主提供可信且独占使用的本地存储根。

## SDK 会话检查点

显式配置私有 `DSH_HOME` 并给 `sdk-minimal` 追加 [cache.patch.yml](../examples/cache.patch.yml) 可启用。课程只识别内建的存储根声明，不执行补丁中的表达式。默认不启用。普通 V4 会话继续使用日志作为事实依据。插件将派生状态放进 `storages/session_projcache/sessions`，使用第 7 版域与分文件布局，声明能识别第 3 至 6 版的外壳。会话头包含格式、创建时刻、初始目录、继承身份和确切继承条数。业务行分别保存算法版本 `ver`、零基末尾 `seq` 和状态 `val`。初值游标为 -1。

一个列表视图只返回提供公开视图且当前有效的行，进度取其中最小值。旧格式回退仅取同来源的标题。恢复要求身份和确切切点一致，已观察过的事件不重复应用。恢复准备若被坏行阻断，用完整日志从零再做一次。缓存内仍可能出现类型正确却过时的值，不能据此决定读写授权。SDK 实际会话、历史、工具权限与请求状态照旧用日志和当前配置校验。

创建时保存一次，已提交事件按配置计数或等待首个未写事件的计时器，回合结束及释放时也保存。日志提交失败不得写出更靠后的缓存。已启动的缓存写失败不阻止日志使用。课程 Go 顺序同步写入，TS 对分离副本排队。项目没有为此新增官方 SDK 方法。缓存可含提问、提示段、待处理消息和本机目录，备份也有相同风险。请把整个存储根留在仓库之外。

## SDK 模型环境引用

选用 `llm-deepseek` 的 `apiKeyEnv` 指定环境变量名，例见[补丁](../examples/model-reference.patch.yml)。默认读取 `DEEPSEEK_API_KEY`。课程额外允许 `DSH_MODEL_` 开头、`_API_KEY` 结尾且中间有非空标识的模型变量。已有名字可由宿主的 `DSH_MODEL_KEY_REFS` 以逗号分隔授权，项目补丁不能自行扩充。模型实际取值只从进程环境读取，配置里不要填写秘密。API 密钥专用路线不向账号回退。值去除头尾空白后必须只含可见 ASCII。引用名称越权或格式错误会在启动时返回配置错误。合法引用找不到值或取到空串时，SDK 仍可初始化，推理尝试以 `MISSING_CREDENTIAL` 结束。非空候选清理后为空或含非法字符时，推理尝试以 `INVALID_CREDENTIAL` 结束。两者都不会发送目录或推理请求。已指定的别名从终端、命令、Hook 和 MCP 的自动继承环境中移除。显式 MCP 映射由另外的配置声明控制。

[Go](../go/internal/credentials/authorization.go)和 [TS](../ts/authorization.ts) 的通用服务按作用域和记录名登记流程。调用者选择方法，目标键只有一个进行中的申请。进入提交前可取消，迟到的回调没有写入资格，已经开始提交后等待写入结果。结束时查本次更新证据并确认该键仍然存在，再对外通知。进程内记录不提供原版本地文件持久化，没有新增官方 SDK 线协议方法。

## 宿主内的账号服务

由宿主配置平台、通知与推理三个来源，开发回环 HTTP 须显式开启。账号服务复用进程内记录和授权流程。项目补丁没有登录、导出凭据或改写这些目标的能力。Go 入口为 [account.Open](../go/internal/account/account.go) 或 `Attach`，TS 为 [DeepSeekAccount.open](../ts/account.ts)。宿主绑定本机的明确端口，把匹配的 HTTP 请求交给 `Callback` 或 `callback`，并在关闭时释放服务。登录窗口和平台会话只面向宿主，不拼入模型上下文和会话日志。

`StartSignIn` 复用进行中的尝试，按客户端生成的随机状态与 PKCE S256 发起登录。初始化、等待浏览器、交换和提交期间只能有一轮。来源或路径不符交给其他路由。字段不唯一、缺失、状态不符或方法不符返回 400。合法回调已领取且还在交换时返回 410。成功提交后返回 302，取消返回 204，交换失败时网页显示受限的本地失败页，桌面返回 204。尝试终止后不再公布授权链接。平台响应上限 65536 字节，禁止自动跟随重定向。

`GetProfile` 先消费本轮一次性的交换投影，失败时可回退到最近一次成功的同轮资料。余额分别保留两个钱包数组中的十进制字符串。通知批次验证间隔，跳过不支持的条目，详情必须与请求编号一致。账号头请求遇到 401 或平台过期码 40003 时只撤销匹配的授权，失效后的旧响应丢弃。`Watch` 合并刷新并优先交付凭据变化，`WatchExpiry` 按次交付。显式退出先删除本机记录，失效旧访问对象并异步通知平台。默认远端登出最多首次加五次重试，退避从一秒开始逐次翻倍。

## 账号提供方与模型目录

通过 [补丁](../examples/account.patch.yml) 装入 `llm-deepseek-account`，在 `initialize` 中显式选择 `provider` 为 `deepseek-account` 和非空 `model`。模型目录、推理、文件操作只使用账号授权。Go 宿主可将已经登录的 [Service](../go/internal/account/account.go) 交给 `NewProvider`。课程 SDK 子进程可从宿主环境的 `DSH_ACCOUNT_ACCESS_TOKEN` 取得临时授权，`DSH_ACCOUNT_BASE_URL` 指定推理部署。不给授权时没有可选项，调用返回 `ACCOUNT_SIGN_IN_REQUIRED`。请用回环测试练习，不把个人配置写到补丁中。这两个环境项都从工具环境剔除，账号退出不会改写父进程环境。

从推理部署的同一来源读取 `GET /models`，不跟随跳转。目录检查当前产品版本、Messages 协议、输入输出类型、上下文与生成容量。已拒绝模型在初始化时返回 `CLIENT_UPGRADE_REQUIRED` 或 `MODEL_UNSUPPORTED`，实际调用前重新检查。未被列出的已知模型保留解析事实。已授权但冷读取失败时回退内建列表。请求时限默认 5000 毫秒，最大缓存年龄默认 600000 毫秒。首次共用加载，过期时先返回旧值。授权归属变化时清空旧结果，旧请求结束时检查代次。

`lesson-controller` 增加教学方法 `models/list`。当前账号路线下，空参数或相同 `provider` 返回 `{models:[...]}`，包含编号、显示名、可选说明与标签、输入能力、上下文及默认输出数量。提供方拒绝当前授权后，同一进程改为空数组。原版分别提供选择器和能力查询，最小 SDK 不增加此方法。

模型声明决定系统指令和工具变化的位置。`in-history` 可表达工具增加与移除，`addition-only` 在移除时重建，缺省仅用开头声明。额度不足映射到 `ACCOUNT_QUOTA`。401 只拒绝当前授权，产生 `ACCOUNT_TOKEN_INVALID`，随后请求需要重新登录。退出时进行中的账号轮次按 `deepseek-account/signed-out` 钩子取消，保留未处理的收件箱。

## SDK API Key 目录和默认值

[示例](../examples/api-models.patch.yml)的 `llm-deepseek` 段支持 `models` 整表替换、`maxTokens`、`defaultContextWindow`、`thinking`、`reasoningEffort`、`modelsTimeoutMs`、`modelsMaxAgeMs`、`fileQuotaCleanupBatch` 与已授权的 `apiKeyEnv`。地址由启动环境给出。默认只在 HTTPS 官方来源与有序内建表完全相同时读取根路径 `/models`。显式声明空数组会清空选择器。官方目录没有成功快照时以本地表为准，拿到有效空表则尊重空表。当前端在 `lesson-controller` 请求 `models/list` 时，仅展示已选路线且已有授权的模型。额外公开 `defaultReasoningEffort` 和 `defaultMaxTokens`，不发送连接参数。

每行以 `id` 标识，支持名称、说明、窗口、输出长度、文本或图片能力、图片预算、系统指令和工具更新方式。默认长度优先读模型行，其次读路线。初始化参数显式指定的长度优先于两者。强度可为 `off`、`low`、`high`、`max`。`thinking: disabled` 时默认关闭并且只允许 `off`。不支持的选择不消耗初始化机会。旧请求头里的两个 `adapterDefaults` 字段独立表示参数是自动填入的。即使窗口与系统更新方式没有变化，恢复后的有效默认值也可能变化。

[Go](../go/internal/discovery/official.go) 与 [TS](../ts/official-provider.ts) 共用第 231–248 章的目录解析语义。当前 SDK 启动时绑定模型上下文和图片策略，推理前再检查目录拒绝和消息历史能力。手写模型表如需更新可修改补丁并重新启动。未实现原版的所有运行中配置替换。

## SDK 配置编辑与会话选模

限显式 `--profile lesson-controller` 且宿主设置了绝对目录 `DSH_LESSON_PROFILE_DIR`。宿主以目录中的 `cordis.patch.yml` 保存 `agent-default-model` 覆盖。测试使用独立临时目录、[模型补丁](../examples/api-models.patch.yml)与回环服务。普通 SDK 保持原来的初始化要求。入口不读取项目提供的任意环境引用，也不启用 YAML 脚本执行。该目录变量从工具的子进程环境剔除。

`initialize` 同时省略 `provider` 与 `model` 时读取默认配置，显式推理强度优先于新会话的继承值。恢复时优先使用会话中待用选择，再取上次请求头，缺少记录才取宿主默认。显式选择了一整条初始化路由时沿用既有 SDK 规则。

| 控制器动作 | 输入和可见结果 |
| --- | --- |
| `session/modelCatalog` | 返回 `default`、`routableProviders`、`groups`、`failures`。空组隐藏，故障只报告归类。与单一运行路由的 `models/list` 区分。 |
| `session/initializeDefaultModel` | 配置过 API 引用则保留默认值。否则查询账户目录，保留仍可用的账户模型及其强度，或等待首项保存。无可选项报 `session/provider-models-unavailable`。 |
| `session/selectModel` | 对已打开的主会话提交 `sessionId`、`provider`、`model` 和可选 `reasoningEffort`。校验实际可选性及能力，非法项报 `session/model-unavailable`。返回 `selected`。相同已记录选择不重复追加，可再次请求保存。 |

会话将 `model/selection` 先写入日志，下一步再整体接纳新适配器，当前步骤的重试沿用已捕获的路由。宿主默认值单独排队保存。失败只在标准错误输出 `session/default-save-failed`，退出会等待已入队的保存。子任务和维护期间拒绝直接选模。摘要优先用助手消息来源，再查最近的有效请求头，最后用当前绑定。这个入口没有实现原版完整的 Typert 传输、自动恢复未打开的会话或任意插件动态配置。

文档合成按部署层、当前配置、可选用户层和命令行覆盖排序。只有当前配置可写。保留 `!!js` 为符号，写前检查生效值与原文，协调失败尝试恢复，外部文件又变时拒绝覆盖。配置与本地文件操作合作锁以目录中 `package.json.lock` 为锚点。当前课程的模型宿主只挂载内建默认层和指定的配置文件，完整分层可在独立编辑器实验复现。

## 教学宿主的设置表单

显式启动 `lesson-controller` 并由宿主提供绝对路径 `DSH_LESSON_PROFILE_DIR`。在初始化完成后使用以下本地 JSON-RPC 扩展。原版远程服务使用 Typert，教学线路沿用本项目的 SDK 帧格式。

| 方法 | 传入 | 返回 |
| --- | --- | --- |
| `settings/describe` | 空对象 | `writable`、`hasDocument` 与 `namespaces` |
| `settings/update` | `ns`、`patch`、可选 `expectedRevision` | 在当前在线字段上合并后的新描述 |
| `settings/replace` | `ns`、`section`、可选 `expectedRevision` | 从继承值起步的新描述 |
| `settings/mutate` | `ns`、`ops`、可选 `expectedRevision` | 一次提交有序路径操作后的新描述 |

`ns` 默认注册 `agent-default-model`。显式启用预设注册表时还提供 `agent-preset-registry`。每条路径操作为 `{"op":"set","path":["model"],"value":"store-small"}` 或 `{"op":"unset","path":["reasoningEffort"]}`。空路径取消恢复整页继承值。`schema.uid` 指向同一响应的 `schema.refs`，编号只在该张模式图内有意义。`base`、`value`、`user` 分别为继承、生效和用户原始覆盖的投影。三个视图及模式中的默认值都剔除声明为只写的数据。`secrets` 按位置给出 `path` 与 `set`。

版本在设置服务实例内从 0 开始，首次描述时建立。保存与编辑器共享写锁，同步磁盘后再比较期望值。版本不合返回 `error.message=settings/conflict`，`error.data` 只含 `ns`、`expected`、`actual`。其他被拒绝的编辑返回 `settings/rejected`，请求外形错误可返回 `gateway/bad-request`。表单处理配置结构，显式切换会话模型仍走 `session/selectModel` 的目录校验。

## 教学宿主的代理预设

显式启用 `--profile lesson-controller` 并加载[预设补丁](../examples/presets.patch.yml)后，在 `initialize` 完成后使用下列课程扩展。原版预设服务的远程方法经 Typert 提供，这里使用本地 SDK 帧。`agentPreset` 是非空预设编号，与权限模式选择互相独立。

| 方法 | 请求 | 成功结果 |
| --- | --- | --- |
| `agentPresets/list` | 空对象 | `presets` 数组，含默认标记和可选故障说明 |
| `agentPresets/read` | `agentPreset` | 编号、可选名称与说明，`content` 为筛选后的 YAML |
| `agentPresets/inventory` | 空对象 | 记录可用状态与各行启用情况的预设数组，无条件表达式正文 |
| `session/create` | `sessionId`、可选 `agentPreset` | `sessionId`，立即保存空白会话头 |
| `agentPresets/select` | `sessionId`、`agentPreset` | 生效的预设编号，仅允许尚未进入第一回合的会话 |

创建依次选取显式编号、个人默认、部署默认。找不到指定编号、没有默认项、声明有故障、进入回合之后选择，分别得到 `agent-preset/not-found`、`agent-preset/no-default`、`agent-preset/invalid`、`agent-preset/locked`。预设注册表启用且配置了持久编辑器时，`settings/update` 可以修改 `agent-preset-registry` 中的 `selectedDefault`，仅影响后续新选择。

头部 `agentPreset` 表示创建值。选择事件 `agent-preset/selected` 的 `data.agentPreset` 替换投影。已持有同一版本且已记录同一编号时不重复写入。回放顺序决定重开选择。进程内子代理跟随当前父绑定的版本，进程外按编号重新查找。公开文档仅展示编号、名称、分组、开关和外层说明，插件参数和表达式留在可信侧。

## 插件提及与安装计划

本节是独立组件契约。教学输入见[插件样例](../tests/fixtures/plugin.json)。前端提及写作 `@[展示名](dsh-plugin:包名)`，标签对反斜杠与右方括号转义，起止位置用 UTF-16 单元，终点不占用。只扫描用户的正文块，按包名保留首次出现的标签。

- 最多查询八个包。补充消息记录 `source.kind = plugin-reference`、`form = recall`、`version = 1` 和选中的 `packages`。每包最多列十二行，总数另存 `rowCount`，发生截断时设 `rowsTruncated`。课程只保留经过筛选的静态与运行字段，省略本地绝对路径、配置和说明正文。引用本身不给予安装或执行权限。
- `path`、`tarball`、`git` 与 `registry` 分开处理。省略软件源时沿用配置，显式空值交给本机包管理器。未知的本机来源不得隐式串到公共候补。故障归属为 `registry` 才可能换源，取消、耗尽和目标主机错误都应终止。版本候选保留标签、发布时间及预发布标识。
- 构建策略只在受控配置目录的 `pnpm-workspace.yaml` 中处理具体键。已有布尔决定不覆盖。待定值是字符串 `set this to true or false`。批准前锁内重读，发现过期项返回 `plugin-manager/stale-approval`，保留全部旧字节。成功时一次发布新文档。

## 教学宿主的插件管理入口

`--profile lesson-controller` 配合环境变量 `DSH_LESSON_PLUGINS=1` 和绝对路径 `DSH_LESSON_PROFILE_DIR`。使用独立的实验目录，`package.json` 的 `dsh.profile.bundles` 给出选择，包内 `dsh.bundle.patch` 给出补丁文件，`cordis.patch.yml` 表示用户覆盖。本实验处理声明数据，不执行任意包入口。未启用时方法不可见，用户文本中的引用不会触发自动查询。

| 课程 SDK 方法 | 参数或可观察行为 |
| --- | --- |
| `pluginManager/listPlugins` 与 `pluginManager/listBundles` | 分别读取实例与包，允许写入才发回补丁编号。省略本机路径、实际配置和未确认目标 |
| `pluginManager/setPluginEnabled` 与 `pluginManager/setBundleEnabled` | `entryId` 或 `name` 加必填布尔 `enabled`。写回前重新检查目标、平台与管理保护 |
| `pluginManager/listVersionExemptions` 与 `pluginManager/setVersionExemption` | 读取精确版本表及警告。指定 `packageVersion`、`runtimeVersion` 与 `enabled`。增加还须 `acceptRisk=true` 并符合当前运行时 |
| `pluginManager/removeBundle` | 接受 `name`。本章默认宿主不执行外部卸载。检查管理权、已启动与仍占用等状态 |
| `pluginManager/operations` | 返回当前进程最近 128 个操作事件，包含开始与完成等阶段，不含原始参数或错误正文 |

管理结果中 `changed` 只比较清单、补丁、构建策略及例外文件。`application` 独立报告应用状态。缺少热更新时，成功写入后仍可能得到 `restart-required` 和 `no-hmr`。错误用 `error.code`。课程在本步用户输入里展开插件引用，历史中的 `plugin-reference` 消息照旧读取。真实回环实验见[第 337 章](../book/337-pluginround.md)。

## 受控的本地插件归档

在教学插件入口的基础上，由宿主同时指定 `DSH_LESSON_PNPM_NODE` 和 `DSH_LESSON_PNPM_SCRIPT` 两个受信任程序的绝对路径，才开放以下方法。两项都缺少时保持关闭，路径无效时初始化失败。宿主使用独立实验配置目录。安装在该目录内操作，且不能通过请求指定程序、命令参数、环境变量或外部软件源。

| 方法 | 输入和可验证结果 |
| --- | --- |
| `pluginManager/inspect` | `spec` 只能是配置目录内的普通归档文件名，例如 `stock.tgz`。接受小写字母、数字、短横线、点、下划线，限 `.tgz` 或 `.tar.gz`。不打开目录外的路径或符号链接。查询时还不能确认包声明 |
| `pluginManager/installBundle` | `spec` 和可选 `enabled`、`requestId`。缺省尝试启用。只安装可明确传假。成功写入后在 `bundle`、`version`、`application` 分别看包、版本和运行结果 |
| `pluginManager/waitForInstall` | 以 `requestId` 等待同一次安装的结果，结束并移出运行表后再问返回空值 |
| `pluginManager/cancelInstall` | 在安装阶段接受停止并等到清理完成。阶段为应用时返回 `too-late`，找不到运行记录返回 `not-running` |
| `pluginManager/progress` | 最近 128 个阶段事件。保留请求编号和尝试序号，不保存命令日志正文 |
| `pluginManager/removeBundle` | 通过第 334 章的检查后，启用本地包管理器的宿主可移除归属本配置且已释放的包 |

[Go 组件](../go/internal/plugin/package_lookup.go)和 [TS 组件](../ts/plugin-package-lookup.ts)另提供由可信宿主配置的查询、列表与更新。对注册表、Git、路径和压缩包分型。安装前快照只覆盖 `package.json` 和 `pnpm-lock.yaml`，对进入应用后失败的升级另给 `restore`。未检查到可信来源时不自动向其他来源查询。包管理允许的文件类型和程序必须由宿主提前确定，不能从模型输入构造可执行文件。

## SDK 插件管理工具

先按上一节启动带本地管理器的 `lesson-controller`，额外设置 `DSH_LESSON_PLUGIN_TOOL=1` 才给主会话开放 `plugin_manager`。该开关不会给子任务、只读状态工具集或未装管理器的会话增加工具。模型操作的范围跨同一份配置下的会话。只读或工作区权限下，所有动作逐次请求 `danger-full-access`。宿主通过 `approval/request` 回答本次 `callId`，会话权限保持原值。课程的审批理由仅附经过筛选的目标与必要的参数，审批状态和工具日志属于本地运行资料，不应导出。

| 动作 | 输入和返回 |
| --- | --- |
| `list_plugins`、`list_bundles` | `offset` 默认零，`limit` 默认 25，可取 1 到 100 的整数。`entries` 只含当前页，`total` 给出公开清单长度，末页 `nextOffset=null`。 |
| `set_plugin`、`set_bundle` | `target` 分别取准确条目标识和包名，必须明确给出 `enabled`。 |
| `list_version_exemptions`、`set_version_exemption` | 先取运行时版本。修改需要精确包版本、运行时和开关，授予前必须就该版本组合获得用户的风险确认，设置 `acceptRisk`。 |
| `install_bundle`、`remove_bundle` | 安装需另配离线包管理器，目标仅限配置目录下普通归档文件名。外部软件源和构建授权不能从课程模型接口传入。移除目标为包名。 |

缺参或非法分页返回工具错误 `INVALID_ARGS`。管理拒绝作为字符串化 JSON 返回，判断 `application`，生效无需额外步骤，其余分支附 `nextStep`。`changed` 只说明持久化改动情况。工作区权限、单次批准和版本豁免分别判定。

## SDK 插件热更新

`lesson-controller` 指定 `DSH_LESSON_PROFILE_DIR` 并开启 `DSH_LESSON_PLUGINS=1` 后，可选 `DSH_LESSON_HMR=1`。没有开启时仍沿用启动时组合。开启后监听当前配置目录的 `package.json` 和 `cordis.patch.yml`，工具和控制器共用一个管理器，配置变更在同一条队列中串行处理。若另开 `DSH_LESSON_PLUGIN_TOOL=1`，工具入口还要求 `@deepseek-ai/dsh-plugin-manager/tools` 行活跃。现有两个会话在下一次请求检查可用工具，已发出的模型请求不会重写。

- 成功保存配置且重组生效时，管理回执可返回 `applied`。已选包改到新目录要重启，原因是 `package-moved`。宿主依赖和没有托管入口的实例可以分别保留 `host-module` 与 `unmanaged-plugin`。
- 读失败保留上一次可用配置。已进入启动阶段的行若启动失败，显示启用但未运行。手动刷新可重试，重复的同一故障可作为告警返回，本次必需的行失败仍要报告。
- Go `EnableHotReload` 与 TS `enableHotReload` 仅允许宿主提供工厂。可选源码监听只覆盖已登记的本地实现和声明的依赖。先准备候选，再逐项切换。启动失败后重新调用旧启动函数，无法恢复的实例标记为未运行。这个入口属于进程内 API，没有新增任意加载文件的 RPC。
- 两端轮询文件身份，默认间隔 100 毫秒，可合并连续通知。若同一文件在两次采样间变化后恢复原身份，可能无法观测。原版使用文件系统监听和实际模块加载缓存。

## 单次任务命令

`headless`、`--profile headless`、`--profile=headless` 接收同一任务。补丁放在应用选项之前。普通模式把进度送到标准错误，把答案写到标准输出。`--json` 逐行写出会话、回合、步骤、助手块、工具及最终结果。进度字符串上限 8192 字节，每行含换行最多 32768 字节，最终答案单独输出。只有明确完成退出码才是零。

默认状态目录为 `~/.dsh-lesson`，互读实验显式指定隔离的 `DSH_HOME`，不要叠加 `DSH_STORE`。授权目录必须为绝对物理路径。文件工具默认限制在项目和显式授权目录，课程没有开放原版所有临时根。错误摘要过滤任意内部文本。工具事件和答案可能包含任务内容，日志不应直接提交。

## 启动前的配置检查

从 [第 390 章](../book/390-argprefix.md) 开始。启动器先消费一段已知参数，首词短写或 `--profile` 只能选一次，每个 `--patch` 接一个文件。遇到应用参数就交还整个后缀。无选择器的帮助和版本不创建目录。早期教学命令继续走各自入口。

| 选择 | 输入 | 标准输出 | 状态 |
| --- | --- | --- | --- |
| `--dump-default-config` | 仅选中的包层，拒绝显式补丁 | 按连续来源分段的 YAML | 成功 0 |
| `--dump-config` | 包、配置目录、全局、命令行补丁 | 带首次来源与实际改写者的 YAML | 允许未命中目标的警告 |
| `--dump-config-schema` | 与有效 YAML 相同的层 | 一个 JSON Schema 2020-12 文档，含 `x-cordis` | 完整为 0，不完整为 1，诊断写标准错误 |

不同导出模式互斥，均不接受应用参数。无效输入在生成文档前失败。退出 1 且已有文档时仍可检查 `entries` 和 `diagnostics`，不能把文件非空当成校验完整。补丁校验入口为 `#/$defs/patchList`。普通更新的 `name` 是条件，不能改名，`config` 整体替换。只有 `group: true` 的子项加入外层补丁索引。include 使用自己的补丁索引和当前递归栈。课程只读配置目录内的 JSON 或 YAML，拒绝链接，单文件 4 MiB，收集深度至多 32，条目至多 4096。

选择内置配置时可在 `DSH_HOME/profiles/<name>` 初始化模板，缺省使用 `~/.dsh-lesson`。未指定配置根目录的最小 SDK 直接运行时保留临时存储。自定义名称须有清单或明确用 `--from-default-profile` 指定模板。**替换会丢弃旧目录中的用户补丁与插件**，不可用于已有内置名字。`cordis.yml` 是每次重置为空列表的加载锚点，不用于保存补丁。实际可执行的课程模板为 `headless` 和 `sdk-minimal`，以这两份有序清单建立的自定义配置也可分发。其余模板可检查，不推断对应客户端已经实现。

两端从受控声明表生成 Schema，不导入任意外部插件，不执行 YAML 表达式。未知配置保留位置并报告错误。输出可能带本地文件路径和用户业务数据。不要把原始输出当成可公开的审计报告。

## 在启动前管理插件

命令行形式为 `dsh plugin --profile <name> <command> [args...]`。命令管理本地配置目录，没有新增 SDK 方法或模型工具。参数解析在第一个需要转交的词处停止。`plugin --help` 不落盘。保留名称 desktop、目录穿越、重复选择和空动作在执行前拒绝。

| 命令 | 成功时的效果 | 拒绝或异常 |
| --- | --- | --- |
| `version-exemptions` | 打印当前配置可读的精确版本规则，空集合为 `{}` | 损坏的条目产生标准错误警告，查询不修复原件 |
| `allow-version 包名@精确版本 --dsh-version 精确运行时 --accept-risk` | 对当前运行时添加一项明确授权，重复批准不重复写入列表项 | 缺少确认、版本范围、运行时不符或不可重写的文件均无成功回执 |
| `revoke-version 包名@精确版本 --dsh-version 精确运行时` | 移除匹配项，允许移除旧运行时授权 | 不能附带风险确认，禁止覆盖损坏文件 |
| 其他词 | 在配置目录直接启动本机 pnpm，保留参数数组和输出通道 | 找不到命令返回 127。包管理器本身返回非零时保留原码。安装后校验或启用被拒绝时返回 1 |

管理入口先持有配置替换锁和 `package.json` 写锁，再对缺失清单做初始化。不会重建 `cordis.yml` 或解析用户层。默认只读取课程内置数据与当前配置。可选 `DSH_LESSON_INSTALL_ANCHOR` 由用户设为可信安装目录内的绝对 `package.json` 路径，供附加包查找使用。课程只认本次安装树和当前配置范围内的候选。内置配置层优先于本地同名依赖。对外部包先找首个实际清单，再检查是否有补丁，空目录不算命中。

相对的 `.`、`..`、`./`、`../` 及带 `file:`、`link:` 前缀的同类路径按调用目录固定。转交前检查前一次运行标记，建立修改前的文件快照和直接依赖快照。仅 `add`、`i` 和 `install` 的显式目标进入尽力预查。离线跳过远程元数据查询，路径预查限调用者允许的目录树。管理进程的 HOME 位于该配置的 `.plugin-manager`，继承的环境受限。只有当前本地调用的主进程输出实时转交，预查和修复不混入标准输出。

安装成功后核对实际变动，遇到不可接受的依赖先恢复旧文件再修复依赖树。没有可用旧锁时使用 `--config.lockfile=false`，旧锁存在时用 `--frozen-lockfile`。修复失败单独提示。通过校验后才计算选择列表，已禁用的旧依赖不因安装其他包而自动启用。平台拒绝保留依赖，整批选择不变。更多例子见[实验](labs/plugin-command.md)和[差异记录](original-dsh.md#管理插件时究竟改了哪一层)。

## 从包层启动已实现的应用

[第 418–425 章](../book/418-appshape.md)把受控包层的结果接入单次任务和最小 SDK。启动器按内置包的**相对顺序**选择应用。内置部分必须恰好等于 `[base, headless]` 或 `[sdk-minimal]`，仅这一步省略外部包。简称来自 `@deepseek-ai/dsh-` 前缀。两种合法宿主都用完整清单按原顺序解释实际补丁。没有匹配宿主时拒绝启动。

- 每个额外包独立核对位置、平台、版本和所有补丁文件。包缺失、不可用或有文件解析失败时跳过整个包，保留清单以便下次重试。明示的用户覆盖文件错误会终止启动。接纳后的包数据保留在内存中，后续装配不按路径重开包文件。没有跨目录的文件系统快照。
- 可运行的外部包只允许修改已有目标，带非空 `id`、可选的同名 `name` 断言、数据对象 `config` 或布尔 `disabled`。插入、改变组结构、动态代码和其他字段会被拒绝。对照原版目标匹配规则，目标尚未出现、名字不匹配的修改跳过。分别组合内置树与完整树，对同一位置的最终有效字段做差异检查。未实现的有效改动会终止启动，不会退回其他应用。
- 文件工具 `tool-fs`、会话标题 `session-title` 接受课程已有的配置及开关，`attachment-local` 接受课程已有的配置。存储条目 `sessions` 和 `session-persistence-jsonl` 只接收 `root` 为固定引用 `!!js dshHomePath('sessions')` 且 `compression` 为 `none` 或 `zstd` 的两字段对象。这里仅匹配符号数据并传递编码，不执行表达式，也不把新的目录交给存储模块。
- 文件插件的 `disabled` 和 `config` 分别保留最后一次写入。配置对象整体替换，`applyPatch` 缺省跟随 `edit`。禁用分支明确关闭五个文件工具，并在可选清单里移除该插件。用户层仍按店铺、主目录、命令行应用。回环模型点名请求未注册的 `write` 会收到工具错误，无文件副作用。其他工具和宿主访问控制各自独立。
- 这条链路不提供第三方 JavaScript 加载、平台通用宿主或动态换包时完整的工具定义复核。可执行的变更集合小于静态导出范围。重现步骤和实际回执见[从店铺到收据](labs/tool-activation.md)。

## 工具目录在一次请求内发生变化

一次模型请求携带一个直接可调用的工具集合。运行 MCP 的每家店独立保留当前目录。成功读取完整目录后一次发布，目录中的远端工具持有这次发布的身份。未完成的刷新不撤掉已发布的目录。断开连接时撤回可调用项，保留按需加载的名字。下次成功发布时从每个 Agent 的选择中删除已不再提供的名字，后续上架需要重新选择。

| 检查点 | 判断 | 可观察结果 |
| --- | --- | --- |
| 调度分类 | 定义有效且分类器明确允许并行 | 其他情况独占调度，不调用已失效的分类器 |
| 准备 | 直接工具必须来自本步且定义仍有效。只供程序内部的绑定若被直接点名，提前拒绝 | 特殊拒绝带可直接调用的入口提示，跳过执行前策略 |
| 等待策略 | 普通未注册或已失效的名字仍能被策略拒绝 | 策略拒绝为 `HOOK_DENIED`。策略允许也不能补回缺失的定义 |
| 执行前 | 再检查同一家店的发布身份和当前选择 | 旧请求不能调用下架或重发的工具。返回 `UNKNOWN_TOOL` 与 `ToolNotFoundError` |
| 已发出 | 用该次调用捕获的条目解释结果 | 不因换表重发或丢弃成功结果。远端明确拒绝旧会话时的重连规则不变 |

Go 在 `Registry.prepare` 留住首次查到的工具，由 `Current` 读取此刻的状态。TS 在 `dispatchSDK` 和等待后的执行入口使用同样的两个时点。静态工具无须提供检查函数。普通教学协议保留原有的 `unknown_tool`。只有 SDK 提供上述错误分类。模型端根据 `tool_use_id` 关联回执。

这组语义仅限[已验证的入口](original-dsh.md#同名工具在执行前后发生变化)。当前 MCP 适配器用目录的发布身份代表由它重新注册的各个远端定义。选择表的作用域为各个 Agent，动态工具的作用域为各家服务。身份检查不跨外部调用加锁，也没有承诺能取消远端已经接收的操作。

## 编辑器与应用 SDK 的协议边界

`--profile acp` 使用逐行 JSON-RPC。连接先 `initialize`，按会话处理 `session/new`、`session/resume`、`session/prompt` 与 `session/cancel`，通过 `session/update` 回传进度。一项写入需要批准时，由宿主回调 `session/request_permission`。一次许可只属于当前请求。见[编辑器实验](labs/acp.md)。

`--profile sdk` 使用原有 SDK 消息，装配应用工具、时间上下文和按需启用的文档操作。[交付实验](labs/sdk-app.md)区分 `present` 事件和真实文件。`schedule_create` 接收两行 RRULE，`schedule_list`、`schedule_view`、`schedule_edit` 通过宿主任务表操作。`expectedUpdatedAt` 不一致时返回 `schedule_conflict`。V2 接受 V1 行，当前 SDK 支持已加载的现有会话。到期提醒写入下一回合，外部修改说明排到下一步。见[时钟与任务](labs/sdk-app.md#6到期提醒怎样进入会话)。

[恢复日程](labs/calendar.md#6提醒已送到下一分钟能再送吗)时，最近回执和收件箱使用 `(targetSessionId, messageId)` 关联。旧消息仍排队时，空闲目标用 `agent/inbox/spliced` 取消旧位置，再把原消息放到 `next-turn` 末尾，不新增收据。同批任务等到整个会话空闲再扫描。若任务表没有写入上次回执，收件箱本身无法阻止同一个到期点再次入队。
