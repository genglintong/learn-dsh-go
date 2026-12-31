# 349 一次安装从断线到重新启动

把前十一章放回同一个库存助手。下面的命令只需要 Go。它启动的子进程是用 Go 写的包管理器实验替身，只在临时目录里读写固定的水果数据。

```sh
cd go
go test -count=1 -v ./internal/plugin -run '^TestDeep349Purchase$'
```

第一次连接中断。第二次顺利安装。重开才看见库存条目。先找出输出里的这三个时点，接着在 `go` 目录继续动手。

在 `go` 目录运行

```sh
go run ./cmd/learn 349
go test -v ./_work -run '^Test349'
```

在 `_work/349_packagecounter.go` 补全 `InstallOutcome`。先读[用例](../go/learn/349_packagecounter_test.go)，再对照[参考实现](../go/learn/349_packagecounter.go)。

## 重试怎样证明恢复真的发生了

打开[练习驱动](../go/internal/plugin/lesson_driver_test.go)。第一条 `add` 会把 `unfinished` 写进清单，写一份不完整的锁文件，再向标准错误输出 `ECONNRESET`。第二次请求来到候补源时，驱动先检查那个多余的键还在不在。若没有恢复，它就拒绝继续，不能蒙混过关。

原版 DSH 从 [`registryPlan`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1074-L1086) 取出候选，先恢复再发下一条命令。[`attributeFailure`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1095-L1105) 用故障类别和目标来源判断能否切换。把故障改成磁盘空间不足，换软件源也解决不了，此时应直接失败。

## 进阶实作　把查询安装和应用连成一轮实验

```sh
go run ./cmd/learn -deep 349
go test -overlay=./_deep349/overlay.json -v ./internal/plugin -run '^TestDeep349'
```

在 `_deep349/package_install.go` 重建 [`install`](../go/internal/plugin/package_install.go)，用[进阶测试](../go/internal/plugin/deep349_test.go)检查。

## 沿一次真实的子进程返回路径阅读

在 Go 里从 `install` 找到 `stagePackage`，再进 `addAttempts`。命令退出后依次核对文件、唯一包名、兼容性和补丁，最后才标记应用。原版的 [`selectBundle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1144-L1155) 也在验收之后。对照 [TS 的同一轮操作](../ts/plugin-package-operations.ts)，找到捕捉错误并恢复文件的范围，解释为什么应用失败会留下另一份回执。

最后去看[真实 pnpm 实验](../tests/sdk-plugin-packages.mjs)和[双向交接](../tests/sdk-plugin-host.mjs)。它们使用独立配置、只含两份数据文件的本地归档、离线模式和禁用脚本的包管理器，运行条件见[实现账本](../docs/IMPLEMENTATION.md)。真正的 pnpm 还会创建依赖链接和自己的锁文件。这些行为要由真实程序核对，课堂里的固定故障由 Go 子进程负责复现。

[348 升级失败后如何找回可用旧版](348-restoreversion.md) ← [全书目录](README.md) → [350 为什么查看插件也要先问一次](350-checkaccess.md)
