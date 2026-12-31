# 64 过期结果怎么清，才不会误删旁边的文件

存档已经能并发写入。运行一个月后，磁盘上可能同时有上月的结果、今天的文件、同名的链接和人工放进去的笔记。只按“最后修改时间早于 30 天”判断，哪一项最危险？

在 `go` 目录运行，先读 [Test64](../go/learn/64_expire_test.go)，再打开 `_work/64_expire.go`。

```sh
go run ./cmd/learn 64
go test -v ./_work -run '^Test64'
```

基础练习只有一张事实表，没有删除操作。先用第一个用例手算。

| 名字 | 普通文件 | 属于存储服务 | 修改时刻 | 截止时刻 5 应选中吗 |
| --- | --- | --- | --- | --- |
| old | 是 | 是 | 3 | 是 |
| edge | 是 | 是 | 5 | 否 |
| new | 是 | 是 | 9 | 否 |
| alias | 否 | 是 | 2 | 否 |
| note | 是 | 否 | 1 | 否 |

## 第一步　先限定哪些目录可以看

把 `trusted` 改为假，输出应为空。问清路径来自哪里，再考虑年龄。原版 DSH 的 [`gatherSweepRoots`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/cleanup.ts#L418-L430) 把发现的默认目录和当前目录合并，尽量避免对同一物理位置重复工作。随后 [`isTrustedDirectory`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/cleanup.ts#L47-L54) 在 POSIX 主机上检查目录类型、属主和写权限。

为什么当前目录可信还不够？如果某一层父目录可以被别人改名，检查前后的同一个路径可能指向不同位置。原版 [`hasProtectedAncestors`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/cleanup.ts#L72-L94) 沿父目录检查写权限，并处理共享临时目录的 sticky bit。它还在遍历时只接受形如 `session-` 加十二个小写十六进制字符的名字，见 [`SESSION_DIR_RE`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/cleanup.ts#L301-L330)。

## 第二步　分开判定文件类型和时间

在 [Go 参考实现](../go/learn/64_expire.go) 中恢复三个条件。`Regular` 必须来自对目录项本身的观察。如果跟随符号链接去检查，看到的可能是另一处的普通文件。原版 [`sweepSessionDir`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/cleanup.ts#L225-L260) 使用 `lstat`，修改时间等于截止点时仍保留。

先只添加文件类型，再加严格小于，再加 `Managed`，每步重跑后看哪些名字消失了。最后这个条件是课程额外的限制。原版在可信的会话目录内按普通文件和时间判断，课程还要求符合自己的命名规则。两者对一个陌生的旧笔记会有不同选择。

## 第三步　清理在哪个时刻启动

原版 [`runCleanup`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/index.ts#L114-L118) 根据保留天数计算截止点。只初始化官方 SDK 然后立即关掉，我们的测试里文件还在。增加一次真正的回合，等宿主关闭，再检查才看到了过期项消失。这个差异帮助我们发现，启动客户端和装配处理任务的插件是两个时刻。

Go 的 [Store.Start](../go/internal/spill/store.go) 通过 `sync.Once` 每个运行实例只做一次准备。TS 的 [SpillStore.start](../ts/spill-store.ts) 复用同一个进行中的 Promise。课程把清理限制在显式配置的根目录里，默认临时根不会扫描别的进程。示例 [spill 配置](../examples/spill.patch.yml) 把保留期设为 0，表示不触发回收。需要跨次整理的部署应选择专用根目录并明确设置天数。

## 进阶实作　只清理过期普通文件

```sh
go run ./cmd/learn -deep 64
go test -overlay=./_deep64/overlay.json -v ./internal/spill -run '^TestDeep64'
```

[进阶测试](../go/internal/spill/deep64_test.go) 只在测试创建的临时目录中操作。[dropExpired](../go/internal/spill/cleanup.go) 接收已经打开的目录和固定时间，测试不依赖等待。先确认 `filename` 匹配，再用 `Lstat` 查看当前项。只在它是预期属主的普通文件且 `ModTime().Before(cutoff)` 时调用单项移除。

测试会连续跑两次。临界点上的文件、链接、空的子目录和陌生文件都需要保留。由外层尝试移除已经空掉的会话目录，遇到新增文件就留到下次。不能递归清空整棵树。课程以本机 POSIX 权限为验证范围，不能把这些检查当成对任意并发路径替换的完整防护。

[63 同一个工具连跑两次，完整结果保存在哪里](63-locator.md) ← [全书目录](README.md) → [65 字节、字符和估算 token 到底在数什么](65-units.md)
