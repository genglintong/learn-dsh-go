# 321 点击批准前另一人改了策略怎么办

店员打开审批页时，`apple` 和 `box` 都在等待决定。页面没有刷新，另一位维护者已经拒绝了 `box`。店员点下“同意这两项”，现在有两个时刻的状态。哪一个决定磁盘上最后写什么？

在 `go` 目录运行

```sh
go run ./cmd/learn 321
go test -v ./_work -run '^Test321'
```

在 `_work/321_builddecision.go` 补全 `ApprovePending`。先读[用例](../go/learn/321_builddecision_test.go)，再对照[参考实现](../go/learn/321_builddecision.go)。

## 把一个循环改成两个

先故意把检查与写入放到同一个循环。第一项 `apple` 通过，马上改成同意。第二项 `box` 已被拒绝，函数返回错误。此时调用方以为操作失败，可原来的字典已经改变。Go 的映射被传入函数后仍指向同一份数据，返回错误并不会帮你撤销这次修改。

修复时先遍历一遍，只检查所有名字是否还处在待定状态。任何一项不满足都返回旧值。整批检查结束才克隆映射，再走第二遍写入。试一遍只批准 `apple`，观察 `box` 保留原来的决定。

## 进阶实作　重读策略并一次提交整批同意

```sh
go run ./cmd/learn -deep 321
go test -overlay=./_deep321/overlay.json -v ./internal/plugin -run '^TestDeep321'
```

在 `_deep321/builds.go` 重建 [`ApproveBuilds`](../go/internal/plugin/builds.go)，用[进阶测试](../go/internal/plugin/deep321_test.go)检查。

磁盘版比内存版多一个竞争窗口。锁应该覆盖读取、判断和写入，把读取放在锁外就可能拿着旧资料进入临界区。课程通过 `editPolicy` 获取写锁，重新读入文档，校验后交给[共用写入函数](../go/internal/atomicwrite/publish.go)发布。

读进阶用例的三处检查。混合申请失败时文件字节不变。批准一个仍待定的键后，文档里该键确实是布尔值。同一批准请求再发一次，返回 `ErrStale`，不能把之前的同意当成新的一次授权。

## 原版 DSH 放在哪个阶段处理

从安装入口的 [`approvedBuilds`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1024-L1036) 跟进 [`approveBuilds`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L90-L93)，它重读策略，任何过期项都会使整批失败。[`writeFileAtomic`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L93-L96) 在全部校验后一次写出。Go 和 [TS](../ts/plugin-builds.ts)在这个过程外还共用课程的文件锁。锁能约束配合使用同一锁的写入者，对直接外部改文件的进程没有这项保证。

到这里有了具体的批准记录，还没有装上插件。下一步要把“配置里选了它”“运行中的实例已经生效”和“包文件实际存在”分开观察。

[320 再次安装会把之前的拒绝冲掉吗](320-pendingbuild.md) ← [全书目录](README.md) → [322 为什么没装的包也会出现在列表里](322-bundlecatalog.md)
