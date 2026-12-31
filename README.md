# lesson-09 · 接通 SDK 回执与消息流

这是第 09 阶段的 Go 与 TypeScript 练习快照。完成第 09 阶段。接下来可在主线继续学习会话恢复。

在这个工作树的根目录运行。请使用单独的练习目录和合成数据，保留主分支作为教材。建议使用 macOS 和主分支推荐的 Go 与 Node.js 版本。

```sh
npm ci
npm run lesson -- 09
```

三位课号、`--read` 和 `--practice` 的入口在 **main**。回到主工作树看 `docs/lessons/README.md`，确认这一课的起点与完成版。旧版实现只供本地复现实验，勿接入真实凭据或暴露到网络。

[运行时契约](docs/protocol.md) · [许可与来源](THIRD_PARTY.md)

---

下面保留这一步当时的课程说明。关于学习顺序和最新命令，请以主分支为准。

# 从零搭建 DeepSeek Harness

一套给后台开发者的 100 课实作。十个单元各自从一个会失败的 Git 检查点开始，给出完整报文、关键状态、Go 与 TS 的实现片段，以及从失败到通过的命令。先把一个 prompt 送进模型，再实现工具回环、能力装配、磁盘会话、DeepSeek SSE 和 stdio JSON-RPC。

Go 和 TypeScript 各自实现完整教学运行时。两端共享 wire contract 和黑盒测试。官方 TypeScript 源码按固定 commit 阅读，课程实现与上游的接口及存储差异见 [源码索引](docs/sources.md)。

- [从第 001 课开始](docs/lessons/01-first-turn.md#001-最小的黑盒入口)
- [查看全部 100 小课](docs/lessons/README.md)
- [从我们写出的每一步对照原版 DSH](docs/original-dsh.md)
- [贯穿实验：挂起、进度、落盘与中断](docs/labs/attempts.md)
- [对齐账本和第 09 阶段原版 SDK 实验](docs/parity.md)
- [查看项目规则和门禁](AGENTS.md)

## 本地运行

使用 Node 22+、npm 和 Go 1.21+。从项目根目录执行以下命令。

```sh
npm ci
npm run build
go_dsh() { ./dist/dsh-go "$@"; }
ts_dsh() { node ./dist/ts/cli.js "$@"; }

go_dsh run 'report 3'
ts_dsh run 'report 3'
```

两个进程都输出一行 JSON。文本为 `catalog:ok | total:21`，事件从 `turn.started` 开始，记录两次模型请求、两次工具调用及其结果，再以 `turn.completed` 结束。

```sh
DSH_PROFILE=status-only go_dsh run 'report 3'
```

此时文本为 `catalog:ok | tool_denied`。状态查询仍可执行，总价工具被 profile 拒绝。

第 094–096 课实现一个可选的标签插件。在参考实现中运行以下命令得到 `label:3`。

```sh
DSH_EXTENSIONS=catalog-label ts_dsh run 'label 3'
```

### 跨进程恢复

本例使用合成输入，临时目录路径用来演示重启。

```sh
dsh_lesson_store="$(mktemp -d)"
DSH_STORE="$dsh_lesson_store" go_dsh run 'remember 合成订单'
DSH_STORE="$dsh_lesson_store" ts_dsh run recall
DSH_STORE="$dsh_lesson_store" go_dsh replay demo
```

TS 回答 `recall: 合成订单`，Go 回放两个完成的 revision。回放不触发模型调用。

### 通过标准输入驱动

```sh
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"run","params":{"prompt":"total 2"}}' \
  '{"jsonrpc":"2.0","id":2,"method":"shutdown"}' | go_dsh rpc
```

替换为 `ts_dsh rpc` 可得到同样的响应。第 1 条响应的 `result.text` 为 `total:14`，第 2 条响应的 `result` 为 `null`。详细格式见 [运行时契约](docs/protocol.md)。

### 观察失败回合

```sh
dsh_lesson_store="$(mktemp -d)"
DSH_STORE="$dsh_lesson_store" DSH_AUDIT=1 DSH_MAX_ROUNDS=2 go_dsh run loop
DSH_STORE="$dsh_lesson_store" ts_dsh attempts demo
DSH_STORE="$dsh_lesson_store" go_dsh replay demo
```

第一行 run 以 `round_limit` 失败，TS 仍能读到失败事件链。回放返回空数组。RPC 客户端可在 run 请求传 `"events":true` 实时订阅事件。 [状态约定](docs/protocol.md) · [跨进程中断实验](docs/labs/attempts.md)

## 源码怎么读

```mermaid
flowchart LR
    A[CLI / stdio RPC] --> B[App]
    B --> C[Agent loop]
    B <--> D[Session journal]
    B --> I[Durable attempt log]
    B --> J[RPC progress]
    C --> E[Model provider]
    C --> F[Tool registry]
    F --> G[Catalog tools]
    E --> H[Scripted / DeepSeek SSE]
```

先在课程代码中把请求从入站追到最终文本，再找上游同一职责。上游利用 Cordis 装配模型、工具、会话和 agent loop，课程用显式注入展示这几处依赖。工具集只包含固定目录查询和总价计算。课程的 JSON-RPC 方法集和 journal 格式以本仓库契约为准。 [DeepSeek Harness 固定版架构](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/docs/architecture.md)

| 职责 | Go | TypeScript |
| --- | --- | --- |
| Agent loop、脚本模型 | [runtime.go](go/harness/runtime.go) | [runtime.ts](ts/runtime.ts) |
| 工具注册及权限 | [tools.go](go/harness/tools.go) | [tools.ts](ts/tools.ts) |
| App 与会话日志 | [app.go](go/harness/app.go) · [store.go](go/harness/store.go) | [app.ts](ts/app.ts) · [store.ts](ts/store.ts) |
| 尝试日志及状态查询 | [attempts.go](go/harness/attempts.go) | [attempts.ts](ts/attempts.ts) |
| HTTP 和 SSE adapter | [deepseek.go](go/harness/deepseek.go) | [deepseek.ts](ts/deepseek.ts) |
| CLI 与 RPC | [main.go](go/cmd/dsh/main.go) · [rpc.go](go/cmd/dsh/rpc.go) | [cli.ts](ts/cli.ts) · [rpc.ts](ts/rpc.ts) |

## 验收

```sh
npm run lesson -- 001
npm run lesson -- 089
npm run lesson -- 08
npm run verify
```

三位数字选择小课，脚本会输出标题和文件行号，并运行关联用例。两位数字选择实现阶段。原版的离线测试和请求对照命令见 [逐步对照](docs/original-dsh.md#复跑的方法)。完整门禁检查编译、Go 格式与 vet、课程编号和本地链接，以及通过真实子进程执行的共享契约。 [100 课练习顺序](docs/lessons/README.md)

默认门禁不连接模型服务。已在本地环境配置 `DEEPSEEK_API_KEY` 并选择可用的模型 ID 时，可以手工核对真实 API。用脚本模型跑过同一笔任务后，发送合成 prompt 走真实 provider。

```sh
DSH_PROVIDER=deepseek DSH_MODEL=deepseek-flash go_dsh run 'Reply with ready.'
```

同一命令可将 `go_dsh` 替换为 `ts_dsh`。实际模型调用由服务计费。 [官方模型与工具示例](https://api-docs.deepseek.com/guides/tool_calls/)
