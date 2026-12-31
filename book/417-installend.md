# 417 安装失败后怎样知道真的恢复了

店主说“安装失败了”，你拿到的只有一个退出码 1。现在可以安全重试吗？也许旧版本已经恢复，也许清单恢复了但安装树仍是坏的，还可能新依赖已经装好了，只是本机平台不能启用。

本章把前面的判断接成一次可观察的安装。最终交付是知道还原到了哪一步，下一次启动会读到什么。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 417
go test -v ./_work -run '^Test417'
```

打开 `_work/417_installend.go`，补全 `FinishPluginRun`。先读[测试输入和预期](../go/learn/417_installend_test.go)，再核对[参考实现](../go/learn/417_installend.go)。

## 先画出成功路径，再逐处切断

包管理器开始前，运行时保留了清单原文、锁文件原文或缺失状态，以及直接依赖的包清单快照。基础练习从该进程退出时开始。用 v 记安装后核对、r 记恢复、a 记启用，把调用顺序和最终结果写在一起。

| 观察到的事件 | 执行顺序 | 返回码 | 还能确认什么 |
| --- | --- | --- | --- |
| 子进程退出 23 | 空 | 23 | 没有进入 DSH 的核对和启用，不承诺 pnpm 未改文件 |
| 新版本不兼容，恢复成功 | vr | 1 | 已还原旧文件，重装成功，本次安装仍失败 |
| 版本冲突且重装也失败 | vr | 1 | 恢复不完整，需另行检查依赖树 |
| 平台不支持 | va | 1 | 保留新依赖，启用列表未更新 |
| 两项都通过 | va | 0 | 已接受此次操作 |

1. 子进程没有成功时保留它的退出码。此时不能推断哪些修改完整落盘，所以不进入正常的启用流程。
2. 安装后重新读取新清单和变动过的真实依赖，核对版本及成员。拒绝时先恢复清单和锁文件，再尝试重装。即使重装成功，对这次安装的答复仍是失败。
3. 只有通过核对才走启用。把这一步的失败和恢复失败分开，否则你会误删用户有意保留在磁盘上的依赖。

旧锁文件存在时，重装传入 `--frozen-lockfile`。原本没有锁文件时，先移除这次生成的锁，再传入 `--config.lockfile=false`。空文件和不存在的文件也是两种快照，不能靠字节长度区分。

## 用反例检查实现

让恢复子进程返回 22，而清单文件已经成功还原。只检查清单是否与旧文件一致会得到假阳性。打开[故障注入程序](../tests/plugin-cli-double.mjs)的 `break-repair` 分支，再看[契约](../tests/cli-plugin.mjs)怎样同时断言旧文件还原、坏包仍在、终端提示修复未完成。恢复操作本身也要有独立证据。

## 原版 DSH 怎样处理这一步

- [`exitCode`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L495-L508)　判断能否进入安装后的核对分支，在失败、超时和正常返回之间追踪谁有资格改变选择。
- [`hadLockfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L546-L565)　先还原旧文件再按先前有没有锁文件选择重装方式，最后检查修复进程是否也成功退出。
- [`reconcile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L566-L575)　区分包内容不可信与平台无法启用，两类失败可能共用退出码，留下的磁盘状态却不同。

原版在进程成功且未因停滞被终止时做安装后核对。被拒绝后先恢复文件再执行修复命令，按修复退出状态区分消息。课程复用[原有安装事务的恢复逻辑](../go/internal/plugin/package_verify.go)，用受限进程环境、独立输出通道和固定诊断。课程不执行任意第三方应用代码来验证插件能否工作。能加载配置层只能证明发现和选择过程。

## 进阶实作　安装失败后怎样知道真的恢复了

```sh
go run ./cmd/learn -deep 417
go test -overlay=./_deep417/overlay.json -v ./internal/plugin -run '^TestDeep417'
```

编辑 `_deep417/package_cli.go` 中的 `forwardCLI`。检查[进阶断言](../go/internal/plugin/deep417_test.go)，再对照 [Go 运行时](../go/internal/plugin/package_cli.go)和 [TypeScript 的 `forwardCLI`](../ts/plugin-cli.ts)。

`TestDeep417InstallEnd` 把正在运行的 Go 测试二进制再启动一次，临时目录中的标记限制它只操作合成文件。子进程模拟添加一个不兼容的库存包，重装前会主动检查清单是否已还原。这一层不需要 Node。随后运行[完整实验](../docs/labs/plugin-command.md)中的真实离线 pnpm 对照，回答最后一个问题。看到“安装命令已完成”时，手里还缺哪些证据才能说“这个插件已经生效”？

[416 同批有一个平台不支持其余插件怎么办](416-activateall.md) ← [全书目录](README.md) → [418 店铺换了名字，怎样选对要启动的程序](418-appshape.md)
