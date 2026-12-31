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

## 尝试日志与实时进度

`DSH_AUDIT=1` 需同时设置 `DSH_STORE`。每次有效 run 在 `<store>/.attempts/<session>/<attemptId>.jsonl` 写执行元数据。每行记录一个事件，`seq` 从 1 开始，字段仅为 `seq`、`type`、可选的 `round` 和 `code`。运行时等待事件记录和文件同步后才进入模型或工具调用。写入失败返回 `audit_io`。提示词、完整模型消息和工具结果留在原有会话或输出路径。

`attempts <session>` 查找当前 store 的尝试，可在未启用写入开关的进程执行，输出按 ID 排列。成功回合的会话记录增加可选 `attemptId`，并成为 `committed` 的依据。末尾 `attempt.failed` 表示 `failed`。其余为 `unclosed`，该状态只说明本次读取看不到终态。最后未写完的一行跳过，带终止换行的损坏行或已提交记录关联的尝试文件缺失时返回 `audit_corrupt`。两种查询均为只读。

RPC 的 `run` 增加可选布尔字段 `events`。当它为 true 且请求带 ID 时，服务器执行期间推送 `{"jsonrpc":"2.0","method":"run/event","params":{"requestId":7,"event":{"seq":1,"type":"turn.started"}}}`。随后依原调用返回 result 或 error。收到 `turn.completed` 表示 loop 已完成，收到最终成功响应才确认应用提交。RPC 仍为顺序服务，进度传输不要求启用尝试日志。
