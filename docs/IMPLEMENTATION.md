# 设计与实施账本

课程以终端中的一个请求为起点，沿 provider、消息状态机、工具管线、持久化和进程边界逐步实现。官方 TS 作为源码阅读对象，课程 TS 和 Go 分别实现同一契约。采用一份跨语言黑盒验收和两份独立运行时，章节依序复用上一章的代码。

| 阶段 | 实现入口 | 通过条件 |
| --- | --- | --- |
| 01–02 | `go/harness/runtime.go`、`ts/runtime.ts` | 单回合、工具回填、多工具顺序、错误与终止 |
| 03 | `go/harness/tools.go`、`ts/tools.ts` | profile 同时约束 schema 曝光和真实 dispatch |
| 04 | `go/harness/store.go`、`ts/store.ts` | 本地重启、跨语言恢复、失败隔离及提交冲突 |
| 05 | `go/harness/deepseek.go`、`ts/deepseek.ts` | 本地 HTTP/SSE 检查发包、分片合并和中断 |
| 06 | `go/cmd/dsh/main.go`、`ts/cli.ts` | 连续请求、通知、错误隔离、显式终止和重放 |

采用固定业务工具和可替换 provider。存储以完成的回合为提交边界，同一 revision 冲突时拒绝后提交者。运行时分别使用 Go 直接注入和 TypeScript 接口注入。共享测试检查 wire 行为，项目设计保留两种语言各自的错误处理和 IO 方式。

当前进入共享契约的红灯阶段。完成后在这里记录准确的验证入口及范围。
