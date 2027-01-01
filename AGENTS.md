# DeepSeek Harness 从零实现

## 开始工作

先读 [README](README.md)、[Go 主线](book/README.md)、[课程索引](docs/lessons/README.md) 和 [实现账本](docs/IMPLEMENTATION.md)。修改协议或架构前读 [运行时契约](docs/protocol.md) 与 [上游源码索引](docs/sources.md)。课程的实现增量与上游职责见 [原版 DSH 逐步对照](docs/original-dsh.md)。

续接时先查[开发顺序](docs/go-gaps.md#开发顺序)、[下一项实验](docs/go-gaps.md#下一次从这里开始)与[可读性复盘](docs/teaching-research.md#可读性复盘)。交付后把已测结果记入账本，更新下一项实验。平台目标是 macOS，原版清单仍保留其他系统的历史观察。

## 课程规则

- 先服务想掌握 Agent 原理的 Go 开发者。每章从输入、状态、故障、修复走到原版，给其他语言开发者和初学者补足术语与阅读顺序。主线可只用 Go 做完，TypeScript 供对照。每章从可复现的现象出发，交代本章要新增的行为、动手步骤、Go 与 TypeScript 的入口、共用门禁及上游源码位置。
- 每个单元是一份连续的实现实验。正文给出前一阶段的局限、真实输入和状态演进、Go 与 TypeScript 的实现步骤、一条失败路径和修复后的证据。小课解释一项不变量或设计选择，并给出可以复做的动作和可检查结果。
- 读上游时定位执行路径上的具体符号。教材说明状态归属、IO 顺序、故障恢复及课程与上游在这些地方的语义差异。只提供文件名、题目列表或整阶段绿灯的内容不足以验收教材。
- Go 与 TypeScript 分别实现运行时。两端共享 wire contract 和测试夹具，运行时不互相调用。
- 给上游行为绑定 commit 和路径，明确课程实现的语义差异。更新上游基线时逐条验证源码路径和讲解。
- 宣称与原版对齐时给出行为、原版证据、Go 证据和 TS 证据。原版客户端的实测覆盖实际调用链，协议字段通过只证明对应字段。用 [对齐账本](docs/parity.md) 记录待实现和未验证的维度。
- 默认用脚本模型、回环 HTTP 服务和固定业务数据。工具注册在进程内，模型只能请求当前 profile 授权的工具。凭据只从环境读，避免把 HTTP 错误正文或请求头写入输出、夹具和提交。

## 变更流程

1. 对照课程索引确认最早受影响的章节和入口。
2. 变更共享行为时，先在基础课程的 `tests/course-contract.mjs` 或 SDK 的 `tests/contract.mjs` 补出会失败的验收，再更新协议、夹具和双端实现。
3. 文字改动运行 `node --test tests/course.mjs`。基础课程迭代用 `npm run check:course` 一次构建并检查阶段 01–08。运行时代码改动先测相关课，交付前统一跑一次 `npm run verify`。修改运行方式时额外执行 README 中受影响的示例。
4. 更新章节及实现账本，记录真实命令和覆盖面。保留用户的已有改动。练习目录 `go/_work`、`go/_soloNN`、`go/_deepNN`、`go/_proveNN` 属于读者。用临时副本验证从头练习，勿覆盖读者作答。

## 门禁

| 层 | 命令和范围 |
| --- | --- |
| Go 主线 | 在 `go` 目录运行 `go test ./learn ./cmd/learn ./cmd/book ./cmd/repair`，起点须能编译且在目标断言上失败。练习使用 `_work`、`_soloNN` 或 `_deepNN`，保留已有作答。 |
| 小课和阶段 | `npm run lesson -- 001` 或 `npm run lesson -- 01`。三位课号可追加 `--read` 只读，001–099 可追加 `--practice <目录>` 检查练习树。两位阶段号运行整阶段契约。 |
| 项目 | `npm ci && npm run verify`，检查 Go 格式和 vet、构建 Go 和 TS、运行 Go 测试、验证主线和 100 小课的编号、本地链接及阅读器脚本，并运行全部课程契约。 |
| 上游 | 改动原版对照时执行 `npm run compare:book -- <原版 Git 目录>` 校验引用，再检查符号语义及证据层。RPC 行为可用 `npm run compare:rpc -- <原版 Git 目录>` 验证。 |
| 外部模型 | 环境已有授权凭据且用户允许实际调用时，按 README 单独验证。记录实际服务证据及模拟测试的覆盖范围。 |

交付前按[源码交付清单](docs/publication.md)核对完整历史和教学快照。原创授权与第三方归属见[许可与来源](THIRD_PARTY.md)。遇到敏感信息先读[安全说明](SECURITY.md)。

本地开发与验证使用本仓库路径。发布、权限变更和计费按用户明确授权处理。
