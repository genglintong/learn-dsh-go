# 100 小课

每个小课只推进一个可观察的行为或解释一个系统边界。先做「动手」，再看「验收」核对。每单元列出 Go、TypeScript 和上游入口。顺着练时从对应的起点 tag 写，想看成品时在当前默认工作树运行命令。

| 编号 | 单元 | 动手起点 → 参考实现 |
| --- | --- | --- |
| 001–010 | [终端请求与最小模型](01-first-turn.md) | `lesson-00` → `lesson-01` |
| 011–020 | [消息与回合状态](02-messages.md) | `lesson-01` → `lesson-02` |
| 021–030 | [工具的协议与执行](03-tools.md) | `lesson-01` → `lesson-02` |
| 031–040 | [注册、权限与插件装配](04-composition.md) | `lesson-02` → `lesson-03` |
| 041–050 | [用进程重启理解 Session](05-session.md) | `lesson-04-start` → `lesson-04` |
| 051–060 | [持久化边界与并发](06-journal.md) | `lesson-04-start` → `lesson-04`，并发黑盒用 `lesson-05` |
| 061–070 | [把 Prompt 送进 HTTP provider](07-provider.md) | `lesson-04` → `lesson-05` |
| 071–080 | [从 SSE 分片还原助手消息](08-sse.md) | `lesson-04` → `lesson-05` |
| 081–090 | [用 JSON-RPC 驱动另一个进程](09-rpc.md) | `lesson-05` → `lesson-06`，异常字节加练用 `lesson-07-start` |
| 091–100 | [双语言验收与扩展练习](10-capstone.md) | `lesson-07-start` → `lesson-07` |

## 跟着写

以下命令开一份从工具章节起点开始的练习目录。课程文档留在当前工作树，两个终端可以分别对照。

```sh
git worktree add -b practice-tools ../dsh-lesson-practice lesson-01
cd ../dsh-lesson-practice
npm ci
npm run lesson -- 02
```

如果 npm 访问旧快照中的镜像失败，可以执行 `npm ci`。

此处第 02 阶段会收到 `echo: report 3`，目标是 `catalog:ok | total:21`。按第 011–030 课实现后重跑。切换章节可以另开练习分支或在现有分支继续写。

每课的动作有三类。

- **实现** 在练习分支中改代码，按预期用例验收。当前默认分支包含参考实现，覆盖已有实现时可先从上表起点切出新分支。
- **实验** 改输入、环境或回环 HTTP 响应，观察事件和退出码。记录第一处与预期不同的边界。
- **源码对照** 到固定上游 commit 找到具体职责及差异，并用小课的验收要点核对推导。

`npm run lesson -- 01` 至 `07` 的编号指实现阶段。三个数字的编号指小课，可以用 `npm run lesson -- 001` 打开对应路径并运行该课关联的阶段门禁。通读各阶段的运行约定见 [协议](../protocol.md)，上游路径和借鉴出处见 [源码索引](../sources.md)。
