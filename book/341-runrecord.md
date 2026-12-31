# 341 上一个安装进程真的退出了吗

宿主崩溃后重启，用户马上点第二次安装。此时第一条安装命令可能还在写同一个依赖目录。原宿主的配置锁已经释放，单凭拿到锁无法证明子进程也结束了。

在 `go` 目录运行

```sh
go run ./cmd/learn 341
go test -v ./_work -run '^Test341'
```

在 `_work/341_runrecord.go` 补全 `GuardRun`。先读[用例](../go/learn/341_runrecord_test.go)，再对照[参考实现](../go/learn/341_runrecord.go)。

## 区分四个现场

把实验的三个参数依次当作有无记录、结构是否有效、进程是否还在。没有记录，继续执行。记录损坏，先保留现场。记录有效且进程仍在，等待它退出。只有确认进程已经结束才可以清除旧标记。

这里有个容易造成损失的“修复”。不要看见陌生进程号就终止它，进程号可能已经被系统分配给其他应用。要把自己刚刚启动并持有句柄的子进程，与盘上读出的旧号码区分开。

## 进阶实作　核实进程状态再处理残留文件

```sh
go run ./cmd/learn -deep 341
go test -overlay=./_deep341/overlay.json -v ./internal/plugin -run '^TestDeep341'
```

在 `_deep341/package_runner.go` 重建 [`previousRun`](../go/internal/plugin/package_runner.go)，用[进阶测试](../go/internal/plugin/deep341_test.go)检查。

## 用自己的进程做一个无破坏的反例

进阶测试在临时目录放入空对象、负数和当前测试进程的真实编号。对每份记录，先检查函数拒绝继续，再读回文件核对原文未改变。第一项是缺失字段，第二项是越界，第三项结构没问题但进程仍然存活。

原版 DSH 用 [`recordRun`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L214-L222) 记住进程号和是否按进程组运行。[`activeRecordedRun`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L232-L247) 先校验旧数据，[`treeAlive`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L248-L255) 短暂等待后观察进程树。如果只剩树里的后代，单查父进程会漏掉它们。

对照 [Go 的 Unix 进程检查](../go/internal/plugin/package_group_unix.go) 与 [TS 的 checkPrevious](../ts/plugin-package-runner.ts)。课程先拒绝尚存活的记录，调用方可稍后重试。Windows 的 Go 分支单独检查进程句柄，不能用本机 Unix 实验推断 Windows 整棵子进程树的行为。

[340 输出很多时怎样留下最后的故障](340-outputtail.md) ← [全书目录](README.md) → [342 原本没有锁文件该怎样恢复](342-lockbackup.md)
