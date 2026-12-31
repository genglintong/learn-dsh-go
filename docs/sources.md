# 上游源码与课程参考

DeepSeek Harness 上游基线为 `841f76d3c51966375ebed9b25512ebce4ac02079`。从架构和包地图进入，再根据下面的运行路径读实际实现。课程 Go 与 TS 维护同一行为契约，示例代码为独立实现。 [上游架构](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/docs/architecture.md) · [包地图](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/README.md)

## 从 Go 的一次修改找到原版

[逐章源码导读](../book/reading.md) 索引各章的函数、字段和测试。点击第一列进入实验，点第二列看固定提交的原代码。先按 [Go 入门页](../book/start.md) 的一笔订单练习追踪，再用以下入口深入。

- 拦截模型请求，查看 [Recorder](../go/learn/08_trace.go) 能看见的证据。对照原版的请求投影 [`boundaryMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L706-L724)。
- 跟进 [Go 的工具调度](../go/harness/tool_batch.go) 和 [原版的补位与排空](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L186-L223)。再读 原版的字面替换 [`applyLiteralEdit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L853-L873) 和 [课程工作台](../go/harness/workbench.go)。
- 从原版创建分支种子的 [`buildForkSeed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/fork.ts#L21-L30) 读到 [尾部修补](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L116-L194)，最后到 [Go 的实际发布](../go/cmd/dsh/sdk_native_fork.go)。用[三端对照方法](original-dsh.md#复跑的方法)复查。
- 父会话还没结束时，先读原版 [latestCompletedPrefixBoundary](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts#L71-L85) 与 [fork](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts#L251-L313)，再用 [Go controllerCut](../go/cmd/dsh/sdk_controller_fork.go) 给同一条历史标上默认和指定切点。
- 看工具怎样通过 [`startActivation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent/src/index.ts#L345-L358) 返回启动回执。再读 [notifySettlement](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1323-L1340)。在 [Go 的 Delegate](../go/harness/delegate.go) 中分别找到发布、投递、父模型被再次调用的位置。

- 进入[原版子任务控制导读](../book/reading.md#七查询等待追问与中断)，沿 `reserve`、`waitForInput`、`restoreTarget` 和 `activation.ancestors` 分别追踪名额、唤醒、重开和中断授权。在 Go 中对应[工具入口](../go/cmd/dsh/sdk_control.go)、[消息路由](../go/cmd/dsh/sdk_message.go)和[真实进程实验](../go/cmd/dsh/sdk_control_flow_test.go)。

- 用[项目文件对照](../book/reading.md#八让-agent-修改真实文件)逐步读 `parseReadArgs`、`applyLiteralEdit`、`writeFileAtomic`、`ObservedStateGate`、`seekSequence`、`preflightPatch` 和 `commitPatch`。第一遍只跟状态归属，第二遍以[相同输入](original-dsh.md#真实文件的三方对照)核对显示结果、观察记录和磁盘内容。

阅读器中的[原版片段](../book/assets/dsh-excerpts.json)按原许可随书提供，包含 DeepSeek 的 MIT 许可声明和 fs-patch 引用的 Apache-2.0 条款，路径和行号可回到该提交。见[来源声明](../THIRD_PARTY.md)。在 `go` 目录启动 `go run ./cmd/book` 即可本地对照。Go 练习和运行时均独立实现。

## 按运行时职责查找

| 先读这里 | 找什么 | 课程实现的选择 |
| --- | --- | --- |
| [agent.ts](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L323) | 找 `turn/start`、`step/start`、助手消息落点和 `tools.execute`。 | 一个 turn 内限制模型调用次数，使用显式消息切片和本地事件。 |
| [registry.ts](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/registry.ts#L17) · [pipeline.ts](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L87) | Registry 声明作用域服务，pipeline 编排调度、准备、执行和结果校验。 | 课程起点按调用顺序执行，第 12 阶段的 SDK 路径实现有界并行和独占屏障。 |
| [sdk-minimal 的配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml) | 找 Cordis 配置如何装配一个完整 runtime。 | 启动时手动注入 provider 和 registry，profile 控制工具可见性与调用权限。 |
| [session types](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/types.ts) · [JSONL persistence](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/README.md) | 区分逻辑 SessionEvent、投影和持久化后端。上游在 turn 中追加具体事件，也能记录中止。 | 以成功 turn 为提交边界，每回合一个不可变 JSON 文件，重放读取记录。 |
| [DeepSeek adapter](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts) · [上游 SSE](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L13) · [API 文档](https://api-docs.deepseek.com/api/create-chat-completion/) | 跟一遍 provider 序列化、请求和流解析。固定上游的 DeepSeek adapter 走 Messages 协议。 | 练习使用 Chat Completions 的文本及函数工具子集。 |
| [整轮用量](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/turn-usage.ts#L178) · [浏览器回合尾部](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/client/ui-chat/src/client/conversation-nodes/turn-tail.ts#L91) | 找模型尝试、重试和回合终点怎样形成可公开的精确总量。 | 第 35 阶段从课程 SDK 时间线做同样投影，用 `usage <session>` 读取。 |
| [会话累计用量](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/usage-projection.ts#L111) | 看同一步的样本怎样替换，以及何时结束该尝试的替换位置。 | 第 36 阶段用 `usage --session <session>` 查看四个累计值，包括开放回合中已经结算的尝试。 |
| [上下文压力](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/usage-projection.ts#L169) · [表层变化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/surface-projection.ts#L63) | 找最近报告的提示用量、下一次请求的预测值和窗口各自在哪里更新。 | 第 37 阶段用 `usage --pressure <session>` 查看压缩和裁剪前后的预测值。 |
| [上下文分类](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/breakdown-projection.ts#L144) · [工具定义估价](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/estimate.ts#L101) | 找存活的系统节点、最后一个工具目录和消息累计值怎样各自维护。 | 第 38 阶段用 `usage --breakdown <session>` 逐条检查分类估价。 |
| [请求估价](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/index.ts#L151) · [原始流组装](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/assistant-stream.ts#L424) | 找助手前的表层、原始输出和请求头怎样组成估价基准。 | 第 39 阶段在原版与双端复跑同一估价夹具，并验证 SDK 提前压缩的阈值。 |
| [SDK 包地图](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/README.md) · [SDK server](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L142) | 找 transport、服务对象和推送通知。 | 自定义小型方法集，终端请求、独立 SDK 和其他语言调用共享同一进程边界。 |
| [默认 SDK Bash 装配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L144) · [持久 Bash 注册](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L417) | 找模型看到的 schema、shell 所有权和工具结果中的退出码。 | 第 40 阶段读取默认模型请求，并跨回合和跨会话运行真实 Bash。 |
| [终端数据净化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/sanitize.ts#L27) · [终端输出回填](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L166) | 跟踪 PTY 原始数据、行文本与工具结果剪裁的顺序。 | 第 41 阶段对照同一批命令在三个进程回给模型的原始文本。 |
| [终端回滚缓冲区](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L54) · [从尾部读页](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L434) · [工具还原命令边界](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L94) | 跟踪行和字节淘汰、分页及退出时临时输出的回退顺序。 | 第 42 阶段对照超长输出三种读法和默认终端尺寸。 |
| [终端配置与校验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/config.ts#L70) · [子进程参数及环境](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L62) · [查找终端后端](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal/src/index.ts#L141) | 跟踪补丁决定的启动选项和 Bash 工具使用的后端名，查看后端查找发生在工具执行阶段。 | 第 43 阶段运行真实 PTY 并检查配置失效后的模型回填。 |
| [终端数据到模拟器](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L479) · [PTY 回包与待处理写入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L280) · [Go xterm 一致性测试](https://github.com/gitpod-io/xterm-go/blob/dae5128cb6b377a559b07d4a2d9eb1321f05e390/conformance/README.md) | 跟踪终端原始数据怎样触发写回同一个 PTY 的输入，以及净化后的工具文本从哪里来。 | 第 44 阶段用真实前台程序核对字节，另从模型请求验收回传文本。 |
| [中断前台与重新轮询](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L753) · [本地前台进程组信号](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/terminal.ts#L196) · [超时回传与重置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L352) | 跟踪超时触发的信号、输出继续读取和 shell 何时重建。 | 第 45 阶段让真实前台程序生成中断尾部，并从下一次模型请求读取。 |
| [SDK 等待关闭](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L578) · [终端回包队列](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L280) | 跟踪 SDK 怎样取消活跃 agent，以及终端回包怎样独立于输出采集。 | 第 46 阶段检查关闭前的前台信号、磁盘结果关联，以及输入积压时的超时尾部。 |
| [创建启动操作](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L313) · [后端启动失败清理](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L177) · [启动受工具总时限约束](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L303) | 跟踪首个命令何时可以进入终端，以及启动失败如何变成模型可见错误。 | 第 47 阶段使用自定义 shell 的第一次启动重现五种分支，并检查下一次调用。 |
| [后代身份跟踪](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/terminal.ts#L273) · [信号顺序和关闭确认](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/terminal.ts#L406) | 找到脱离终端的进程如何继续归属于该 shell，跟踪 TERM 到 KILL 的宽限及最后一次退出核查。 | 第 48 阶段在模型回填或 SDK 应答时核对四种进程清理场景。 |
| [配置与宽限边界](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/config.ts#L119) · [轮询判定](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L571) · [初始化发送](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L271) | 沿原始控制标记、可见前缀和前台所有者追踪何时可以发送初始化或回填结果。 | 第 49 阶段从首次写入和模型回填两个时间点验收宽限。 |
| [工具首发和后续空发送](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L322) · [部分输出选择](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L373) | 观察完整结束标记、终端退出、精确提示符与静默如何控制回填。 | 第 50 阶段验证部分结果和下一条命令的 shell 状态。 |
| [每轮发送的缓冲](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L158) · [回退文本的累加和替换](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L338) · [最终输出上限](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L166) | 跟踪全局回滚、每轮新增字节和最终工具正文的边界。 | 第 51 阶段比较非空轮、空轮、单轮字节上限与最终正文上限。 |
| [宿主能力和消息](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/types.ts#L17) · [提问转发和答复验证](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/user-questions.ts#L10) · [阻塞提问工具](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/tool-ask-user/src/index.ts#L36) | 从模型参数追到宿主答复，再跟到工具结果的文本与事件元数据。 | 第 52 阶段用并发会话、倒序回复和 SDK 关闭对照双向请求。 |
| [预执行决策](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L264) · [审计与审批](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-approval/src/index.ts#L243) · [SDK 宿主转发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L180) | 跟踪工具登记、hook 结算、宿主审批与工具启动之间的边界。 | 第 53 阶段核对审批应答前的文件状态、模型回填及事件顺序。 |
| [校验与派发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L286) · [Bash 注册与非空检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L417) | 对比审批之后的 schema 检查和工具体的业务验证。 | 第 54 阶段对照获批参数错误、额外字段与模型可见结果。 |
| [限时提问工具](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/tool-ask-user/src/timed.ts#L187) · [等待与结束](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-questions/src/index.ts#L260) · [SDK 的宿主转发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/user-questions.ts#L23) | 从调用时限追踪到取消通知、模型回填和主动关闭时的错误。 | 第 55 阶段对照等待、迟答、没有宿主和关闭落盘。 |
| [恢复请求校验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L651) · [权限预设解析与恢复顺序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L708) | 区分协议校验、进程状态和组合中的权限服务。 | 第 56 阶段验证错误在恢复历史前返回，普通恢复不请求模型。 |
| [权限预设的落盘与初始化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/permission-presets/src/index.ts#L475) · [PTY 启动](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L204) · [macOS Seatbelt 规则](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox-local/src/profiles.ts#L53) | 从预设日志追踪到 shell 创建和内核的文件写入判定。 | 第 57 阶段用同一条工具调用检查切换及重启后的真实文件。 |
| [命令识别与别名](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-input.ts#L14) · [持久终端的模式检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L37) · [审批变化进入下一步](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-approval/src/index.ts#L207) | 从原生命令的 ID 追到状态变更与带来源标记的提示。 | 第 58 阶段在模型响应前切换，再验证终端占用、强约束和落盘。 |

## 在一次父子交接中放四个断点

| 在哪里停 | 要看什么 | 用 Go 怎样检查 |
| --- | --- | --- |
| [`enqueueLive`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L271-L285) → [`drainLive`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L287-L315) | 判断通知还留在缓冲区，还是写入已返回。进程被强杀时两者会出现不同结果 | [33](../book/33-relay.md) 收到回执后再确认完整记录 |
| [`inboxProjectionDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L94-L119) | 哪个事件清空待归还的一批消息？紧跟着是否已经出现全部输入？ | [34](../book/34-reclaim.md) 归还次序和 [35](../book/35-prefix.md) 再次恢复 |
| [`captureDelegatedPolicyOverrides`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/child-agent.ts#L236-L255) → [`appendDelegatedPolicyOverrides`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/child-agent.ts#L257-L278) | 父会话的权限怎样在子会话保存，哪些信息必须重新读取？ | [36](../book/36-worker.md) 让孩子在父进程刚读过的文件上修改 |
| [`results`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L157-L182) → [`TOOL_OUTCOME_UNKNOWN`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L178-L196) | 已有开始事件，尚无结果。存储能否断定工具没写文件？ | [37](../book/37-outcome.md) 检查文件本身，再用 [38](../book/38-lease.md) 交接写权 |

## 从一次写入走完检查顺序

| 读者的问题 | 原版执行位置 | 回到 Go |
| --- | --- | --- |
| 两个处理器的拒绝理由怎么合并 | [`parseHookOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hook-protocol/src/codec.ts#L59-L78) → [`mergeHookOutputs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hook-protocol/src/merge.ts#L62-L91) | [sdkHookMerge.add](../go/cmd/dsh/sdk_approval.go) |
| 写入已经发生，模型还会看到成功吗 | [`postToolPayload`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L347-L352) → [`postExecute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L576-L591) → [`complete`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L425-L452) | [工具结算](../go/harness/runtime.go)及[写后取消](../go/harness/tool_batch.go) |
| 整批结果的提示什么时候入队 | [`BatchSettlement`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L237-L269) → [`additionalContexts`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L569-L587) | [提交前缀故障](../go/harness/review_test.go) |
| 这几次输入属于几个回合 | [`UserPromptSubmit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L226-L244) → [`Stop`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L281-L291) → [`SubagentStart`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L293-L305) | [不同时间点的检查](../go/cmd/dsh/sdk_turn_hooks.go)与[进程实作](../go/cmd/dsh/sdk_review_flow_test.go) |

## 追查为什么又出现一份项目说明

先看 [visibleBaselineSource](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/index.ts#L47-L65) 能否从当前可见消息里找到基线。能找到就核对 [workspaceBaselineIdentity](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/config.ts#L71-L87) 是否变了。身份没变，再检查 [reconcileInstructionContext](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/state.ts#L251-L291) 的位置集合和 [renderInstructionChains](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/render.ts#L440-L480) 实际保留了哪些文件。用 [50 章](../book/50-visible.md) 的五份请求做对照。

## 追查模型为什么看见某个技能

先按 [roots](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L251-L272)找文件，再在 [collectLayer](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill/src/index.ts#L570-L585) 看同名项何时退出。接下来把 [模型查询](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L141-L163) 和 [用户点名](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L190-L217) 分开走。最后用 [catalogHistory](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L383-L400) 区分旧目录被压缩与从没发过。回到 [Go 的一次步骤](../go/cmd/dsh/sdk_skills.go) 和[八份请求](../go/cmd/dsh/deep56_test.go)逐一验证。

## 项目搜索与文件观察

1. 读 [包装程序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/ripgrep/src/index.ts#L14-L41) 的 `resolveRgPath`、`spawnRipgrep`，再看 [两种工具的装配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/index.ts#L129-L160)。程序路径和模型参数由不同角色决定。
2. 从 [parseRecord](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L136-L161) 跟到 [grepSearchMeta](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/presentation.ts#L130-L138)，再对照 [sampleAcrossTopLevel](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L185-L216)，分别判断命中、预览和卡片是否完整。
3. read 发出的 [fs/observed](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read.ts#L155-L162)与搜索工具提供行号的职责不同。复做 [Go 第 62 章](../book/62-locate.md) 和 [三端实验](original-dsh.md#找出总价函数)。

## 结果保存、预览和恢复

[第 63–68 章原版片段](../book/reading.md)和[双端及原版实验](original-dsh.md#超长结果如何保存和回读)分两条路径。先追 `packages/fs/tool-fs-search/src/grep.ts` 的 `previewedAll` 到 `trySaveFormattedResult`，再看 `packages/spill/spill-local/src/store.ts` 如何隔离命名。另一条从 `packages/spill/spill-policy/src/index.ts` 的 `bound` 向下读 `retainContent` 和 `formatSpillNotice`。最后读 `attachment-local` 的 `carriesRetainedMetadata` 和 `canPassThroughNormalization`，确认恢复图片要保留什么。

## 清单与重复提醒

从 [69–74 章](../book/69-checklist.md)的逐段链接进入固定提交。沿 `packages/todo/tool-todo/src/index.ts` 的 `toTodoList`、`todo/write`、`todosProjectionSchema` 核对显示规则。再到同目录 `reminder.ts` 检查 `installTodoReminder` 保存的任务和回复数。`packages/guard/repeat-tool-reminder/src/index.ts` 里的 `observe` 使用另一份内存状态。跟随 `packages/core/tools/src/batch.ts` 的 `commitReady` 和 `packages/core/agent-loop/src/agent.ts` 里的 `additionalContexts`，在[七步实验](original-dsh.md#一张清单和两种提醒)中核对两个输入相遇的位置。

## 跟一条失败路径读上游

- 在 `migrateV3EventContent` 追踪自定义消息块如何留在会话，再进 Messages 的 `serialize` 定位无法表示的旧内容。用实际回执区分持久化和模型请求的两个校验边界。 [原版正文词表](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/content.ts) · [Messages 序列化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L61)

- 从 `observeRestart` 进入 V3 回合补写，再对照 `remapV3References` 和 `namespaceV3OpaqueEvent`。检查哪些坐标属于当前日志，哪些仍由扩展解释，最后通过一次模型请求确认投影边界。 [原版 V3 迁移](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/migration.ts#L65) · [课程扩展事件实验](labs/sdk-parity.md#87-旧扩展事件怎样保留自己的含义)

- 从 `PlanModeController.set` 入手，按 `hasOpenTurn` 找即时追加和待提交选择。再读它的 `agent/pre-step` 监听、`offerExit` 和工具的 `execute`，对照审批后哪一步关闭模式、宿主关闭时由谁结束回合，以及后续请求还能看到哪些工具。 [原版计划模式](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L237) · [第 64 阶段](labs/sdk-parity.md#59-计划模式何时进入下一步) · [第 65 阶段](labs/sdk-parity.md#60-计划评审怎样决定回合走向)

- 从 `executeGoalCommand` 读目标操作和附件入口，再看 `drive` 怎样等待持久化检查点、定位当前修订号和写入下一个回合。接着读 `QueryActivity` 怎样保存首个终态、`requireDirectHuman` 与 `completionAuthority` 怎样限制自动回合的工具操作。 [目标命令](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/command-goal/src/index.ts#L118) · [回合驱动](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/goal-round-driver/src/index.ts#L144) · [查询终态](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-activity.ts#L138) · [目标工具授权](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/tool-goal/src/authority.ts#L99) · [第 61 阶段实验](labs/sdk-parity.md#56-目标工具怎样区分人的指令与自动回合)

- 从 `Agent.step` 进入准备请求、把上下文加入 session、接收模型流。再读 `buildRequest`，定位 request header 和工具集更新何时进入 session。 [准备和接收](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L422) · [构建请求](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L645)
- 找到 `openTurnClosers` 对不完整工具生命周期分类及合成关闭的过程。将其与课程的查询状态对照，区分提交后的会话投影和只用于诊断的尝试证据。 [尾部修复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L53) · [贯穿实验](labs/attempts.md)

## 教程组织

- 按可观察能力切阶段，并给每阶段一个独立测试入口。 [CodeCrafters Build Your Own Redis 课程定义](https://github.com/codecrafters-io/build-your-own-redis/blob/main/course-definition.yml)
- 先复现重启后状态消失，再用真实进程证明持久化。 [Let’s Build a Simple Database 第 5 章](https://cstack.github.io/db_tutorial/parts/part5.html)
- 从会失败的骨架出发，先验证一段，再回归已完成的行为。 [MIT 6.5840 Raft Lab](https://pdos.csail.mit.edu/6.5840/labs/lab-raft1.html)

## 共享任务板

固定提交的 [agent-team](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src) 中，先从 `index.ts` 定位当前根，再跟 `task-board.ts`、`task-graph.ts`、`journal.ts` 与 `projection.ts`。读操作还需要 `task-view.ts`。对照 [tool-agent-team](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/tool-agent-team/src) 的身份展示和工具可见性。每一步对应的行号在[第 75–80 章](../book/75-teamflag.md)。

## 独立 Bash 与作业服务

从[第 81–86 章逐符号入口](../book/reading.md#十七独立命令与后台作业)按执行顺序走。固定提交的 [startJob](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash/src/index.ts#L547-L574)选择启动方式，[settle](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L619-L654)在释放等待者前记录结束，[deliverSettlement](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L372-L431)决定输出由谁带走。

## 计时器与工具预算

[第 87 章](../book/87-toolclock.md)对照 `packages/guard/timeout-policy` 的执行包装和 `packages/util/timeout` 的原因分类。[第 88 章](../book/88-ticks.md)与[第 89 章](../book/89-burst.md)对照同一提交里的 [Cordis 计时器](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/timer/src/index.ts)。校验程序对这个目录使用与 `packages` 相同的提交、行号、符号和逐字片段检查。

## MCP 连接和目录

[客户端入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/index.ts#L150-L215)按服务挂载连接。[分派和重发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L219-L270)分开处理旧会话拒绝、结构化校验和远端工具错误。[资源工具](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-resources/src/tools.ts#L31-L65)使用另一套按作用域查找的入口。

[逐步阅读](../book/90-rpcpair.md)覆盖 `McpGeneration`、`McpToolLoader`、`publicToolName`、`renderResourceResult` 和 `sendAgain`。底层依赖以原版安装的 `@modelcontextprotocol/client` 2.2.0 为准，分页和新版协商通过真实客户端和临时服务的请求记录复核。

## 网页来源与引用

按[原版对照表](../book/reading.md#二十给铅笔报价找网页证据)打开各步的具体实现。[WebRuntime](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web/src/index.ts#L207-L239)决定查询该交给谁。[`mapAnthropicResponse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-search-deepseek/src/provider.ts#L159-L188)从原生结果块提取来源。[专用 API](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-deepseek-api/src/search.ts#L98-L134)另有发送窗口。[`followAndRead`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-fetch-http/src/provider.ts#L66-L108)逐跳验证。[`mergeSearchResults`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L297-L331)合并跨查询结果。

## 生成会话标题

对照[最小配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L106-L112)、[基础配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/base/cordis.patch.yml#L60-L77)与[SDK 应用补丁](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-app/cordis.patch.yml#L8-L9)，区分本地标题和开关控制的模型调用。[第 106–109 章的符号表](../book/reading.md#二十一给会话起一个能找回来的标题)从输入投影、规范化跟到模型调用和接受结果。Go 的 [Policy.System](../go/internal/title/provider.go) 与 [TS 的 titleSystem](../ts/sdk-title.ts) 沿用[上游提示及输入格式](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title-first-prompt-llm/src/index.ts#L83-L96)，保留其 MIT 许可。

## 日志交付与插件包身份

[符号对照](../book/reading.md#二十二模型请求里的额外数据)列出第 110–113 章的十二个观察点。[日志服务](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-log-deepseek/src/index.ts#L190-L275)负责选择事件、计量并绑定回执。模型适配器中的 [`extensions.accept`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L164-L179)决定何时确认。[包清单](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/plugin-package-inventory-deepseek/src/index.ts#L154-L214)依据活动项和预设整理身份。

## 子代理的多层身份和名额

[第 114–119 章逐处对照](../book/reading.md#二十三从一个助手走到整棵任务树)。原版的[`listDescendants`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/list-children.ts#L67-L132)使用显式栈和已访问集合。[`materialize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L894-L905)按根获取执行名额。[`restoreTarget`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1427-L1446)先切分继承历史。

## 会话目录、投影与全文检索

[第 120–130 章](../book/120-twosources.md)引用固定提交。先在 `packages/session-query/session-query/src/corpus.ts` 的 `load` 与 `projectMany` 找在线来源，再经 `cold-read.ts` 到 `packages/core/session/src/repair.ts` 的 `openTurnClosers`。回到 `tracing.ts` 检查 `traceEvent` 和 `traceSession`。`documents.ts`、`extraction.ts` 负责语义投影。最后沿 `packages/session-query/session-query-sqlite/src/index.ts` 的 `_reconcile`、`_querySessions`、`_queryEvents` 与 `decodeCursor` 复查两类搜索。行为证据见[三端查询实验](original-dsh.md#找回被摘要遮住的报价)。

## PowerShell 的两条执行路径

从 [SDK 最小装配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L82-L95) 看两行终端的系统条件。持久路径沿 `terminal/terminal-bash` 的 `startupSession`、`pollReadiness` 和 `shell/tool-pwsh-persistent` 的 `executeCommand` 查看。独立路径沿 `shell/tool-pwsh` 的 `apply` 与 `shell/pwsh-local` 的 `argv`、`spawnSpec` 查看。各处都在 `packages` 下。[逐步阅读](../book/131-shellscope.md)与[三端实验](original-dsh.md#同一单价与两个进程)分别给出代码和行为证据。

## 斜杠命令与反馈

在 [原版命令包](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src)读 `parseCommand`、`CommandRuntime.execute` 与 `resolveCommand`。再到 [SDK 服务](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src)按 `queryCommand`、`queryCommandImages`、`QueryActivity.accept` 和 `check` 查证入口差异。最后看 [反馈定义](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/feedback/command-feedback/src/index.ts#L59-L128) 与 [`REQUESTED`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/index.ts#L70-L89)。[阅读顺序与精确行号](../book/reading.md)对应第 137–142 章。

## 下载路径与字节交付

从 [session-log-export](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src) 的 `sessionMarkdownResponse` 与 `sessionLogExportResponse` 到 `formatSessionMarkdown` 和 `sessionLogZipEntries`，再查 [attachment-local](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src) 的 `ensureFileReference` 和文件流尾部校验。第 143–151 章各自的[对照行号](../book/reading.md)覆盖两个入口与失败路径。

## 一个工具外层和多个子调用

从 [tool-registry-ptc](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src) 的 `index.ts`、`ts-types.ts` 与 `ptc.ts` 读本步工具的声明、派发和结算，再读 [ptc-runtime-node](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src) 的 `evaluators/scoped-repl.ts`、`output-ledger.ts` 与 `output-json.ts`。第 152–163 章的[上游位置](../book/reading.md)和[三端行为检查](../tests/sdk-ptc.mjs)分别验证源码与运行结果。

## 工作流的三层边界

先读 [tool-workflow](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src) 的 `apply`、`startBackgroundRun` 与 `renderResult`。再读 [workflow-ptc](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src) 的 `index.ts`、`runtime.ts` 和 `host.ts`，追脚本、调度、子会话与清理。最后看 [subagent](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src) 的 `attachStructuredRuntime`、[工具校验](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src) 的 `checkValue` 与 [jobs-local](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src) 的 `readJob`。具体行区间见[逐章索引](../book/reading.md)。

## 观察者如何回读作业

先读 [jobs](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs/src) 的 `JobOutputRead`、`JobEventFilter` 和 `JobEvents`。再到 [jobs-local](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src) 的 `ring.ts` 读按字节保留，在 `events.ts` 找订阅边界，最后由 `index.ts` 的 `settle` 和 `disposeAll` 确认结算与移除顺序。对应[第 178 章](../book/178-watchoffset.md)起的独立练习。

## 从存储声明到文件

[第 184 章](../book/184-storename.md)起，先找 [storage](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage/src) 的 `BackendRegistry` 和 `KvUnit`，再读 [storage-domain](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src) 的 `DomainFacility.open`、`DomainImpl.enqueue`、`KvTableImpl.deleteMany`。最后看 [storage-json](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src) 的 `openSingleUnit`、`loadPerRecordState`、`writeAtomic` 与 `removeDocuments`。从整表切到分文件时，把全局槽和表记录分开核对。

## 检查点的三次读取

对照 [session-projection](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection/src) 的 `viewCheckpoint`、`restoreFloor` 和 `restore`，再看 [session-projection-cache](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src) 的 `cachedSnapshot`、`cachedPredecessorTitle`、`hydratePrepared` 与 `installWritePath`。从 [Session](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src) 的构造器、`announce` 回到[第 201 章](../book/201-resumemark.md)，解释没有新提问时序号也可能变化。

## 模型授权的三层入口

从 [credentials](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials/src) 的 `parseCredentialKey`、`normalizeApiKey` 找到命名与值的边界。[deepseek-auth](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src) 中 `order`、`candidate` 与 `authorize` 负责一次请求的选择。[authorization](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src) 的 `registerFlow`、`begin`、`attempt` 与 `settle` 负责一次授权申请。[原版子进程](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess/src) 的 `scrubbedParentEnv` 另行决定环境继承，详见[第 214 章](../book/214-shellnames.md)。

## 浏览器回调与平台资料

[DeepSeekAccount](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts) 从 `startSignIn` 经过 `run` 到 `session.commit`。登录状态、主动退出和请求拒绝分开查看 `observeUpdates`、`signOut` 与 `expireCredential`。[协议](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/protocol.ts) 的 `loginOrigin`、`browserUrl` 和 `platformRequest` 分别约束监听器、页面和实际网络请求。[资料](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/details.ts)、[通知](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/notifications.ts)、[客户端设置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/client-metadata.ts)和[后台登出](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/logout.ts)各有独立的校验和错误边界。逐段见[第 215–230 章](../book/215-serviceorigin.md)。

## 模型目录、账号调用和取消

[原版解析器](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts) 从 `requestModelListing` 进入 `parseModelListing`。[目录归并](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts) 在 `resolveListedCatalog` 分开可见、可解析与拒绝的集合。[刷新](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts) 经 `view`、`rescope`、`start` 和 `refresh` 控制代次。[账号提供方](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/index.ts) 在 `connectionOf` 取能力，`resolveAuth` 取单次授权，`onRequestError` 决定错误映射。[任务取消](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/account-tasks.ts) 查看运行状态与最近路线。[工具投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/content.ts) 与 [协议转换](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts) 分别处理历史归并和网络编码。

## 目录选择和请求参数来自哪一层

沿[API Key 配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/config.ts)的 `resolveAdapterOptions`、[协议配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/config.ts)的 `resolveModels` 与 `isBuiltInCatalog` 判断订阅资格。再读[提供方](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/index.ts)的 `connectionOf`、`discoverModels` 和 [LLM 服务](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/index.ts)的 `resolveCallWithInfo`。最后回到[模型选择](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts)的 `selectionOfHeader`。本机按[第 249–257 章](../book/249-catalogentry.md)逐项核对。

## 配置编辑与会话选模

[加载顺序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-context.ts) → [配置合成](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts) → [编辑与回滚](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts) → [写入锁](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/atomic-write/src/index.ts)。沿 [默认模型](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-default-model/src/index.ts) 进入 [宿主目录](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/catalog.ts) 和 [选择命令](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts)，再比较 [会话选择投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts)、[下一步](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts) 与 [回答来源](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/answered-route.ts)。逐行对照从[第 258 章](../book/258-patchorder.md)开始。

## 在线设置和表单控制器

- [SettingsForms](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L302-L423) 主导描述和写入，配合 [表单筛选](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/schema.ts#L19-L79)、[只写位置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/redact.ts#L51-L116) 与 [编辑器同步](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L182-L226)。
- [SettingsController](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/settings-controller/src/index.ts#L98-L213) 负责远程视图和错误分类。[原版实验](../tests/settings-peer.mjs) 从指定的本地固定安装加载 `0.2.3-alpha.3` 组件及 `@deepseek-ai/schemastery` 的 `3.20.1` 版本，在内存中构造商店字段。

## 代理预设与工具作用域

- [预设声明](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset/src/index.ts)、[注册与下架](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L107-L178)、[组和条件](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/composition-inventory.ts#L96-L166)、[作用域检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/mount.ts#L69-L111) 用来追踪预设的创建者与使用者。
- 先查[当前选择](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/session.ts#L34-L46)，再看恢复会话时 [`composeAgent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/agent.ts#L304-L317) 取回了哪个预设。对照[根工具表](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L371-L387)和[委派说明](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent/src/index.ts#L218-L225)，区分模型能看到的工具和实际获准执行的工具。
- [原版组件实验](../tests/preset-peer.mjs) 通过本机固定安装中的预设服务、作用域与合成插件观察绑定变化。[双端宿主实验](../tests/sdk-preset-host.mjs) 通过本地 HTTP 模型检查实际提示和工具调用。

## 插件来源和审批

- [第 306–308 章](../book/306-pluginmention.md)。用 [`nextPluginMention`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/grammar.ts#L71-L80) 找到提及插件的位置，再核对[引用摘要](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L124-L161)。
- [第 309–315 章](../book/309-pluginaddress.md)。沿[声明解析](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L70-L92)、[回退顺序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L54-L75)和[错误分类](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-failure.ts#L21-L44)读到 [`attributeFailure`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L945-L953)，确认失败算在哪次尝试上。
- [候选列表](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/versions.ts#L38-L57)、[官方目标](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/official-install-target.ts#L24-L57)与[审批文档](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L28-L96)对应[第 316–321 章](../book/316-nextrelease.md)。组件实验使用固定安装中 `@deepseek-ai/dsh-plugin-manager` 的 `0.2.3-alpha.3` 版本。

## 插件目录、开关与两次启动

- [第 322–325 章](../book/322-bundlecatalog.md)。先对照[目录](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L530-L574)与[声明行](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1229-L1259)，再查 [`PROTECTED_PLUGINS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/official-bundles/src/plugin-manager.ts#L8-L18) 保护了哪些模块，最后看[补丁](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/patch.ts#L25-L76)。
- [第 326–331 章](../book/326-hostplatform.md)。从 [`assertBundlePlatform`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/bundle-platform.ts#L27-L35) 的平台检查读到[版本约束](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts#L44-L101)和[例外记录](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L62-L140)。
- [第 332–337 章](../book/332-selectbundle.md)。从 [`selectBundle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1316-L1336) 追踪启用和停用，接着看[卸载保护](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1194-L1225)、[操作事件](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1407-L1478)和[引用消息](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L193-L238)。

## 插件安装、进程与修复

- [版本列表](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L705-L742)、[查询进程](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L680-L695)与[过程标记](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L214-L255)对应[第 338–341 章](../book/338-lookupanswer.md)。
- [两份文件的恢复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1299-L1314)、[安装后核验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L496-L565)对应[第 342–345 章](../book/342-lockbackup.md)。
- [等待与取消](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1142-L1186)、[新版失败后恢复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L827-L845)与[选择下一来源](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1074-L1117)对应[第 346–349 章](../book/346-commitpoint.md)。原版组件实验沿用固定版本 `0.2.3-alpha.3`。

## 插件管理工具

- [tools.ts](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L13-L160) 给出模型输入、每次审批、分页裁剪与下一步建议。对照 [Go 的结果转换](../go/internal/plugin/tool_result.go) 和 [TS 的结果转换](../ts/plugin-tool-result.ts)。
- [escalation.ts](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox/src/escalation.ts#L210-L262) 将权限不足、宿主决定与取消分别处理。课程实测范围见[第 350 章](../book/350-checkaccess.md)。

## 加载中的插件

- [watchConfig](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/watch-config.ts#L38-L109) 处理路径监听、待处理信号以及关闭时的等待。[ModuleFiles](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/module-files.ts#L39-L123) 保存比较样本与待重启项的基线。
- [planReplacement](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L829-L866) 在反向图里找托管实例，[源码切换](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L668-L755) 把准备、激活和恢复分开。[运行中目录映射](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-resolution/resolver.ts#L141-L154) 说明哪些变化需要拒绝发布。
- [Go 文件协调](../go/internal/hmr/files.go)、[TS 文件协调](../ts/hmr.ts)、[原版组件与 SDK 验证入口](../tests/sdk-hmr.mjs)分别给出文件判断、生命周期和会话证据。

## 单次运行

[启动器](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts) 分发配置，[headless](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src) 处理输入、接管和输出。[文件策略](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox/src/roots.ts) 校验额外目录。阅读顺序见 [372](../book/372-oneshot.md)。

## 启动器与内置配置声明

[390–405 章的逐符号对照](../book/reading.md#四十六启动前查清配置来源)连接 [CLI](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src)、[配置装配器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src)和[内置模板](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/official-bundles/src/bundles.ts)。[本地提取器](../tests/launcher-data.mjs)按提交读取六份包层，并从固定发行版 `0.2.3-alpha.3` 的五份 Schema 拆出 234 个插件声明和稳定词汇。只保留每个插件的投影、是否必填及投影诊断，不保存完整的应用输出。文件系统与文档工具的动态目录在运行时重新展开。

复核需要一份包含固定提交的 Git 仓库、安装好的原版 CLI 发行包和兼容的 Node。源码检查读取 Git 对象，行为测试启动独立进程。以下路径替换成各自的安装位置，安装原版时保持版本锁定。

```sh
export DSH_TEST_PROJECT_BIN=/path/to/node_modules/@deepseek-ai/dsh/lib/bin.js
export DSH_TEST_PROJECT_NODE=/path/to/node
npm run compare:launcher -- /path/to/deepseek-harness
npm run compare:book -- /path/to/deepseek-harness
npm run build
node --test --test-name-pattern='CLI launcher |CLI headless .* launcher selects' tests/contract.mjs
```

`compare:launcher` 默认检查声明漂移，不改文件。仅在有意刷新固定声明时添加 `--write`。核对工作目录、配置根目录、出处与凭据清理后再提交。本次运行原版进程使用 Node 24.22.3，课程测试驱动使用 Node 22.23.2。未指定原版入口时只运行课程两端。原版组件级事件测试另需 `DSH_TEST_AUTH_ROOT` 指向原版安装的 node_modules，`DSH_TEST_AUTH_NODE` 指向配套 Node。

## 插件管理与包查找

[第 406–417 章的逐步对照](../book/reading.md#四十七在启动前管理插件)把启动参数、版本规则、包查找、依赖写入和恢复串起来。先在原版 [CLI](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src) 找到 `runPlugin`，再去[插件管理器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src)读 `runProfilePnpm` 和 `reconcile`。在两者之间检查 `resolveBundleDir` 与 `bundleManifest` 各自负责的判断。先按[贯通实验](labs/plugin-command.md)的前三步复现不写依赖时的选择，再跑跨进程验证。

接上面的启动器配置和构建，在 POSIX 环境指定原版安装使用的模块目录与本机 pnpm 的 JavaScript 入口。原版组件和 CLI 都使用匹配的 Node，pnpm 脚本需与该版本兼容。确认路径确实指向可信安装。测试临时构造无脚本压缩包，以离线模式使用 pnpm。其他故障路径使用固定行为的测试程序。

```sh
export DSH_TEST_AUTH_ROOT=/path/to/node_modules
export DSH_TEST_AUTH_NODE="$DSH_TEST_PROJECT_NODE"
export DSH_TEST_PNPM_SCRIPT=/path/to/pnpm/bin/pnpm.cjs
export DSH_TEST_PNPM_NODE="$DSH_TEST_PROJECT_NODE"
node --test --test-name-pattern='^CLI launcher |^CLI plugin |^CLI headless |SDK headless projection|SDK plugin offline |SDK plugin packages ' tests/contract.mjs
```

省略 pnpm 的两个变量会跳过真实离线包管理器案例。省略原版和组件的变量只验证课程端。见 [CLI 黑盒断言](../tests/cli-plugin.mjs)和 [SDK 包测试](../tests/sdk-plugin-packages.mjs)。检查输出中的实现名与 `real offline pnpm lifecycle`，避免把默认门禁当成三端离线实测。

## 配置包启动与实际工具

[第 418–425 章的 24 个对照点](../book/reading.md#四十八把配置送进运行中的工具)从 `startedBundles` 追到文件工具的注册和派发。先运行[纯 Go 查价实验](labs/tool-activation.md)，再沿用上节的固定发行包、组件和离线 pnpm 设置，在仓库根目录执行。

```sh
node --test --test-name-pattern='bundle boot|^SDK delivery ' tests/contract.mjs
```

[三端启动用例](../tests/cli-bundle-boot.mjs)分别检查整包读取、补丁目标、版本许可、工具声明、下一次模型请求和磁盘结果。选择含 `real offline pnpm changes tools until removal` 的测试核对真实安装与移除。再看[SDK 交付用例](../tests/sdk-delivery.mjs)，检查可选模块清单和工具声明是否同时更新。所有模型服务都在本机回环地址上。测试使用无脚本的包，只证明[列出的宿主与配置形状](protocol.md#从包层启动已实现的应用)。

## 工具目录更新与调用时点

[第 426–432 章的 21 处定位](../book/reading.md#四十九工具换了旧请求怎么办)连接 [MCP 工具注册](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L251-L289)和 [工具执行入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L333-L357)。在前面的原版 CLI 变量之外，审批实验需要同版本 `@deepseek-ai/dsh-hooks-claude-code` 的已安装入口。原版 CLI、Hook 和 Hook 协议模块使用 `0.2.3-alpha.3`。

```sh
export DSH_TEST_PROJECT_BIN=/path/to/node_modules/@deepseek-ai/dsh/lib/bin.js
export DSH_TEST_PROJECT_NODE=/path/to/node
export DSH_TEST_APPROVAL_HOOK=/path/to/node_modules/@deepseek-ai/dsh-hooks-claude-code/lib/index.js
npm run build
node --test --test-name-pattern='^SDK mcp |^SDK PTC |^chapter 10 SDK project |^chapter 10 SDK post |^chapter 10 SDK review ' tests/contract.mjs
```

运行[打印实验](labs/live-tools.md)的最后一条命令只检查本组的七种情形。检查名称中的 `Original`、`after approval` 和 `refuses program-only bindings`。未指定原版时仅运行课程端。指定原版但未安装 Hook 时，涉及该 Hook 的原版用例不会注册。MCP 进程运行本仓库提供的[文具店](../examples/mcp-server.mjs)，审批请求由合成的测试客户端回复。没有依赖远端模型或公网 MCP 商店。

## 应用与日程的固定证据

第 433–450 章的原版符号按章列在[逐章导读](../book/reading.md)。[目录核对程序](../tests/compare-application-api.mjs)检查宿主 API 目录和内置技能文件。[时间核对程序](../tests/compare-calendar.mjs)使用固定提交的 `packages/util/time/tests/rrule.spec.ts`、`cron.spec.ts` 和 `packages/schedule/schedule/src` 中的纯函数，核对时间、编辑和读取结果。它不启动原版 Agent。启动三端 CLI 的证据由[应用实验](../tests/applications.mjs)另行提供。
