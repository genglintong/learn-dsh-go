# 如何参与

从一个能复现的现象开始。改课程、纠正原版对照、补失败测试和修实现都欢迎。平台以 macOS 为准，入门只用 Go 1.26.12+。双语言实验需要 Node.js 22.19+ 和 npm，建议使用已验证的 22.23.2。

## 先选一个小问题

想一起做下一阶段，可以从[单次审批实验](docs/go-gaps.md#下一次从这里开始)开始。先复跑已有用例，再选择一个还没有验证的条件。补充复现步骤、解释一次错误预测，也能帮助后来的读者。

- **教材看不懂。** 写明入口、目录、章号和卡住的那一步。例如“第 05 章中，谁把拒绝结果放进第二次请求？”附一条合成输入和你预测的结果。
- **对照不准确。** 给出[固定版本](docs/sources.md)的路径、符号和触发条件，分别列出原版、课程 Go、课程 TypeScript 的可见行为。没运行的部分标明“未验证”。
- **实现有缺陷。** 先加一个会失败的最小测试，再修实现。基础行为放进[课程契约](tests/course-contract.mjs)，SDK 行为从[完整契约](tests/contract.mjs)进入。两种语言共享输入和期望，各自独立执行。同步更新最早受到影响的章节与[实现账本](docs/IMPLEMENTATION.md)。
- **涉及权限或隐私。** 请先读[安全说明](SECURITY.md)，用私密渠道沟通。

## 在提交前复现

从 `main` 开分支。把个人练习留在 `go/_work` 或独立练习目录，修参考实现时改 `go/learn` 或对应运行时。不要将练习工作树、登录状态、截图缓存或安装产物加入提交。

| 改动 | 从仓库根目录执行 |
| --- | --- |
| 文字、链接与许可 | `node --test tests/course.mjs tests/privacy-test.mjs` |
| 阅读器 | `(cd go && go test ./cmd/book)`，再实际打开受影响的页面 |
| Go 主线 | `(cd go && go test ./learn ./cmd/learn ./cmd/book ./cmd/repair)` |
| 基础实验 | `npm ci` 后执行 `npm run check:course` |
| 双端实现或准备交付 | `npm ci && npm run verify`，另按[交付清单](docs/publication.md)检查已提交的文件 |
| 原版摘录 | [准备原版目录](docs/original-dsh.md#复跑的方法)，运行 `npm run compare:book -- ../original-dsh` 并人工复核语义和归属 |

教程优先讲清输入、状态归属、哪一步失效和修复证据。给一个可以由读者自己修改的条件，说明结果为什么改变。提交 PR 时列出实际执行的命令、结论和未测试范围。不要粘贴真实会话或完整环境。可以在提交前按 [GitHub 的说明](https://docs.github.com/en/account-and-profile/how-tos/email-preferences/setting-your-commit-email-address)选用隐私邮箱。

请确认你有权提交内容，遵循本项目的[代码与教材许可](THIRD_PARTY.md)。如引用第三方材料，请附原始链接、版本、许可、署名与修改说明。
