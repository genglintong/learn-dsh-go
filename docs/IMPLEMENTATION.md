# 设计与实施账本

课程以终端中的一个请求为起点。100 小课沿 provider、消息状态机、工具管线、持久化和进程边界逐步实现。官方 TS 源码提供对照，课程 TS 和 Go 分别实现同一 wire contract。按阶段 tag 可以从上一版代码继续做。

| 阶段和 Git 检查点 | 实现入口 | 验收行为 |
| --- | --- | --- |
| `lesson-00` | `AGENTS.md`、`tests/contract.mjs` | 工程约定、骨架和可复现的首个失败 |
| `lesson-01`、`lesson-02` | `go/harness/runtime.go`、`ts/runtime.ts` | 单回合、工具回填、多工具顺序、错误与终止 |
| `lesson-03` | `go/harness/tools.go`、`ts/tools.ts` | profile 约束 schema 曝光与真实 dispatch |
| `lesson-04` | `go/harness/store.go`、`ts/store.ts` | 进程重启、双语言互读、失败回合隔离 |
| `lesson-05` | `go/harness/deepseek.go`、`ts/deepseek.ts` | 回环 HTTP/SSE、分片合并、断流、并发提交冲突 |
| `lesson-06` | `go/cmd/dsh/rpc.go`、`ts/rpc.ts` | 持续输入、通知、错误隔离、终止和重放 |
| `lesson-07` | `go/harness/extensions.go`、`ts/extensions.ts` | 示例插件装配、重复注册和权限回归 |

存储以完成的回合为提交边界，同一 revision 冲突时拒绝后提交者。工具按确定顺序执行。上游路径与教学实现的取舍见 [源码索引](sources.md)。

## 验收记录

- `npm ci && npm run lesson -- 100` 通过。第 100 课调用 `npm run verify`，完成两端构建、Go 格式和 vet 检查，以及 14 项 Go/TS 共享契约与 2 项课程/链接验证。
- 用独立 Git 快照验证阶段 02 的红灯和绿灯，以及 `lesson-04-start`、`lesson-07-start` 各自的教学红灯。
- README 示例运行真实本地进程，验证双语言工具输出、能力配置、跨进程回放与 stdio RPC。
- 对照固定上游 commit 逐条核对源码链接及行号。模型请求和 SSE 使用本地回环服务验收。实际账号调用未执行。
