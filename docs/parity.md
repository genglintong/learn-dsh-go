# 原版 DSH 对齐账本

基线是官方 `0.2.3-alpha.3` 与源码 commit `841f76d3c51966375ebed9b25512ebce4ac02079`。目标是两种语言都能通过原版调用方验证的行为对齐。课程原有的自定义协议仍作为从零实现的起点。每个对齐结论写明外部入口、输入、顺序、错误和故障时的状态。

## 验收维度

| 维度 | 与原版核对的行为 | 当前状态 |
| --- | --- | --- |
| SDK 进程 | SDK 直连，初始化、prompt/query 收据、事件、wait、resume、shutdown | Go 与 TS 已过官方 SDK 实测所覆盖的文本路径。完整 SDK 方法、持久化收据与通知集待对齐。 |
| Provider | Messages 请求与 SSE，工具块和结果关联，认证、路由、速率与错误 | 文本和函数工具回填已通过回环验收。推理、图片、用量、重试、路由和真实服务待验。 |
| Agent loop | Inbox 的唤醒与认领，step/attempt，取消、失败归还、重试、guard | 待对齐 |
| Session | 事件投影、持久化收据、断进程修复、fork、压缩、存储格式及迁移 | 待对齐 |
| Tool pipeline | schema 和权限、预执行、并发与独占、取消后排空、按模型次序结算 | 待对齐 |
| 插件与 profiles | 服务按作用域挂载、装配顺序、patch、卸载、MCP 与外部扩展 | 待对齐 |
| Runtime 应用 | CLI/headless、SDK profiles、ACP、Web、Desktop 的入口与协议 | 待对齐 |
| 系统能力 | 工作目录与附件、审批、沙箱、子代理、上下文、目标、计划、测试矩阵与发布兼容性 | 待对齐 |

## 第 09 阶段的实现和证据

1. 以一个挂起的本地 provider 验证收据先于 HTTP 请求完成。让同一 Session 的两个输入顺序执行，另一个 Session 的请求可以同时进入 provider。
2. Go 和 TS 分别增加同样的 stdio 模式。保留现有 CLI，用 `--profile sdk-minimal` 进入新服务。按 session 管队列及 idle 屏障，写完整 JSON 行时避免不同生产者相互穿插。
3. 让两个实现使用原版 Messages 请求与 SSE 文本和工具块。拒绝原版子集之外的输入或配置时给出明确错误。
4. 用固定发布版 SDK 直接操作两个进程。保留 SDK 的初始化、请求编码、活动订阅和通知解析。测试层只把子进程启动目标指向各自的实现。
5. 写出仍未覆盖的语义，并保存能运行的失败起点。对照 `lesson-09-start` 与 `lesson-09`。

[原版请求定义](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/types.ts#L18) · [原版 SDK 服务分派](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L629) · [课程总入口](../README.md)

### 证据和边界

- `npm run verify` 通过 30 项，含 5 项 SDK 原始字节和回环用例。它们实测了回执早于完成、会话内串行与会话间并行、显式恢复、关机和 EOF 取消阻塞请求、断流失败、工具错误回填及原生块顺序。
- 固定官方 SDK `0.2.3-alpha.3` 的高级接口实测通过 Go、TS 各自的两轮工具往返、`round_limit` 错误和已提交历史恢复。共享会话还实测了 Go → TS → Go。包内启动测试接缝只选择子进程，SDK 沿用自身的请求编解码和活动订阅。 [复跑步骤](labs/sdk-parity.md#4-让官方包验收)
- 原版发行包的回环探针可复跑 `npm run compare:official -- <bin.js> <Node 程序> shutdown`，也可把末尾换成 `eof`。两种方式都会取消挂起的 HTTP 请求并以 0 退出。
- 当前 SDK 的 inbox 与事件序列属于活进程。会话存储还是课程的已提交回合格式。原版收到输入后记录 SessionEvent，在恢复时修复开放的 turn。官方工具调度和权限栈仍有独立差距。 [原版恢复入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L438) · [原版事件日志尾部修复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L53)
- 第 09 阶段不包含 SDK 启动参数全兼容。按文本接收输入，明确拒绝未实现的选项。课程合并 SDK 入站的多个文本块。模型响应中交错的文本与工具块仍按原顺序送入下一轮原生 Messages。默认存储使用进程私有临时目录。设置 `DSH_STORE`，或设置 `DSH_HOME` 以使用其 `lesson-sdk/` 子目录后，可重启恢复成功提交的回合。真实模型账号未参与验证。

## 下一组验收从崩溃恢复开始

上游固定快照的 `inbox-settlement.spec.ts` 和 `repair.spec.ts` 共 40 项通过。它们把「收到收据」「认领但未进入 step」「已进入 step」「工具调用开始」「完成结果落盘」作为不同状态。目标是在两种课程运行时复现这些边界，再用独立进程 kill/restart 比较投影。已开始执行且缺少结果的工具要标为结果未知，重放阶段不自行重复执行。 [原版认领结算用例](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/inbox-settlement.spec.ts#L35) · [原版中断修复用例](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/tests/repair.spec.ts#L136)
