# 28 文件只写了一半，谁能看见

上章得到了一份候选文本。现在有人在另一个窗口开着编辑器，另有一个测试进程每隔几秒重新打开 `price.go`。如果先把原文件截成零字节，再一点点写入，读者可能在中间读到半个函数。

这一章先把问题缩小到创建一个还不存在的文件 `answer`。**在内容全部就绪之前，目标名应该查不到。目标名已经被别人占用时，不能抢走它。** 做完创建分支，再回头做已有文件的更新。

## 1　让第二位写入者迟到

在 `go` 目录运行，先读 [Test28](../go/learn/28_publish_test.go)，再打开 `_work/28_publish.go`。

```sh
go run ./cmd/learn 28
go test -v ./_work -run '^Test28([^0-9]|$)'
```

测试只操作 `t.TempDir()`。起始函数先把内容读入内存，再调 `dir.WriteFile`。第一条测试可能已经通过，继续往下看。先写入 `first`，再对同一个名字写 `second`，应该收到 `fs.ErrExist`，文件里仍是 `first`。哪一条调用默认允许覆盖？

原版 DSH 的 [`parseWriteArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/write.ts#L24-L41) 处理模型给出的路径和内容。更底层的 [`writeFileAtomic`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L605-L628) 负责让目录里的读者看见完整文件。练习把这两层隔开。调用者已经打开父目录，只允许传一个普通文件名。保留对空名、`.` 和多段路径的拒绝。

## 2　为什么不先 Stat 再写

拿两个终端当作写入者 A、B。逐行推演下面的顺序。

| 时刻 | A | B | 名字 `answer` |
| --- | --- | --- | --- |
| 1 | 检查，不存在 | | 不存在 |
| 2 | | 检查，不存在 | 不存在 |
| 3 | | 写入 `first` | first |
| 4 | 调用允许覆盖的写入 | | second |

两个检查都是真的，第四步却违背了创建承诺。把检查移到写入前一行，只能缩短两步的间隔。我们需要文件系统在**创建目标名的同一个操作里**拒绝已有名字。

## 3　先写草稿，最后交出名字

打开[Go 参考实现](../go/learn/28_publish.go)。可以先只看函数签名，把下面四步填进 `PublishNew`。

1. 用 `rand.Text()` 生成只有程序知道的草稿名。`dir.OpenFile` 使用 `O_CREATE | O_EXCL | O_WRONLY`。只有独占打开成功后才安排 `defer dir.Remove(tmp)`。打开失败时，那个名字可能属于另一个进程。
2. 用 `io.Copy` 把 `src` 写到草稿。测试把两个 reader 串起来，第一个返回 `half`，第二个返回 `io.ErrUnexpectedEOF`。此时即使已经有四个字节，目标名也不能出现。
3. 写入成功才 `Sync`，不管写入成功与否都 `Close`，优先保留第一个错误。对照 [`handle.sync`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L634-L655)。上游使用权限受限的暂存目录，还会根据平台和目标恢复权限。练习直接在已打开目录里用 0600 的临时文件。
4. 用 `dir.Link(tmp, name)` 创建目标名。已有同名文件时这一步失败，不会覆盖。成功时两个名字暂时指向同一个文件，移除草稿名以后目标仍然有效。把这一行和 [`linkFile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L655-L675) 的创建分支对起来看。

手工制造一次错误。把最后一步换成 `dir.Rename(tmp, name)` 重跑。在允许替换已有文件的系统上，第二位写入者会把第一位挤掉。改回 `Link`，再用测试核对目录里只有一个名字。

## 4　更新已有文件要换哪一步

`price.go` 已经存在了，一直用 `Link` 会永远收到“文件已存在”。真实 [Go 写入实现](../go/internal/project/mutation.go) 分两条路。

| 要完成的事 | 最后一步前要核对什么 | 目录动作 |
| --- | --- | --- |
| 只允许新建 | 任务没有被取消 | `Link`，已存在就拒绝 |
| 修改已有文件 | 仍是准备修改的那个版本，旧文件权限已给草稿 | `Rename`，让新的打开请求读到完整新内容 |

在 [TS publish](../ts/project-disk.ts) 找到对应的 `link` 和 `rename`。原版 [`withLocks`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/index.ts#L125-L147) 先按路径键排序，再依次申请锁。例如 A 从 x 移到 y，B 从 y 移到 x，统一顺序避免互相拿着第一把锁等第二把。课程版在一个 SDK 服务内把变更串行，牺牲了无关文件的并行度。

外部编辑器不持有本服务的锁。旧版本检查和 `Rename` 之间仍有时间差，这里没有提供操作系统级的跨进程条件替换。同步了文件数据也不等于断电后目录项一定保留。Windows 权限复制和原版一样可靠与否，需要另外的环境验证。

## 进阶实作　旧句柄和新句柄各看到什么

```sh
go run ./cmd/learn -deep 28
go test -overlay=./_deep28/overlay.json -v ./internal/project -run '^TestDeep28([^0-9]|$)'
```

[进阶测试](../go/internal/project/deep28_test.go) 先取消一次创建，确认连父目录都没生成。再准备同一份“目标不存在”的记录，提交两遍，第二遍必须失败。最后把文件权限设成 `0750`，打开一个句柄留在手里，再发布 `two`。

在 `_deep28/mutation.go` 完成 `target.publishWithMode`。可先写创建，再加更新。用 `t.root.OpenRoot` 固定父目录，读取旧版本时核对 `sameVersion`。重点观察两个读者。

- 旧句柄仍指向原来的文件，读到 `one`。如果直接截断重写，旧句柄也会读到新内容。
- 重新按名字打开会读到 `two`。新文件还要保留可执行位。传给函数的 `inherit` 给出权限来源，移动时来源可能与目标不同。

最后有一处容易漏。增加和清理硬链接都会改变文件状态时间。应该在临时名字清理完**以后**取一次最终版本给下个工具调用。下一章会用一个等长字符串证明，版本只记字节数和修改时间还不够。

[27 把加法改成乘法，为什么要先数一遍](27-literal.md) ← [全书目录](README.md) → [29 两个人都读过旧价，谁可以改](29-observe.md)
