# 09 重启之后，谁还记得单价

在第 2 章，调用方一直拿着 `history`。每次只要把它传进下一次调用，模型就像有记忆。现在退出进程再启动，旧切片已经不存在。谁来保管这份历史？什么时刻算它写成了？

## 1　先从进程外观察

下面在 `go` 目录的 macOS 或 Linux 终端执行，每一行 `go run` 都启动一个新进程。使用临时目录，只放本章的合成输入。默认模型认识 `remember` 和 `recall` 两个指令。

```sh
demo=$(mktemp -d)
DSH_STORE="$demo" go run ./cmd/dsh run 'remember 7'
DSH_STORE="$demo" go run ./cmd/dsh run recall
ls "$demo/demo"
```

第二次会回答 `recall: 7`，目录里有 `00000001.json` 和 `00000002.json`。若第二次换一个空目录，答案变成 `recall: (empty)`。从 [脚本模型](../go/harness/scripted.go) 找 `recall`，它只是向前查找最近一条以 `remember ` 开头的用户消息。它不直接读磁盘。

## 2　让两份 App 接力

```sh
go run ./cmd/learn 09
go test -v ./_work -run '^Test09'
```

`_work/09_store.go` 的 `Open(root)` 接收路径，却把它丢了。第一次的 `Run` 可以成功，第二个实例也能正常运行，唯独结果丢了 7。修复前先给数据画一条路线。

```text
实例 A   Load("demo") = []             → 问 remember 7 → 写版本 1
实例 B   Load("demo") = [版本 1]       → 问 recall     → 写版本 2
实例 B   Load("other") = []            → 问 recall     → 在 other 写版本 1
```

需要共享的是一个持久化位置与会话名。两个 `App` 各自有注册表和模型。保留 `NewRegistry("")` 的错误检查，给构造结果补上 `Journal`。

```go
return harness.App{
    Model: harness.Scripted{}, Registry: registry,
    Rounds: 2, Session: "demo",
    Journal: harness.Journal{Root: root},
}, nil
```

跑 `go test -v ./_work -run '^Test09'`。如果你刚接触 Go，`harness.App{...}` 是在逐字段组装一个对象。省略的字段使用零值，在这里空根目录意味着关闭持久化。构造时没有偷偷读取文件，真正读取发生在运行时。

## 3　别在加完这一行后就翻页

沿 [`App.run`](../go/harness/app.go) 进入 [`Journal.Load` 和 `Commit`](../go/harness/store.go)，用测试中第二次调用做一次代码跟踪。

1. `Load` 按文件名有序读取，跳过未发布的临时文件。它期待下一份正式文件正好是 `len(turns)+1`，并核查记录内部的版本。中间缺了一版时返回 `session_corrupt`，不会假装用户从未说过那段话。
2. `App.run` 展开旧版本的 `Messages`。随后 `runObserved` 维护本次新增消息。模型能读到第一轮两条旧消息和新的 `recall`，第二份记录却只保存新的两条。若每次把完整历史再存一次，下次展开就会重复旧消息。
3. `Commit` 在目标目录里建立 `.pending-*`，完整编码、同步文件并关闭，最后才用 `os.Link` 发布到固定版本名。读者只发现正式文件。这里依赖支持硬链接的本地文件系统，代码没有承诺任意文件系统下的断电持久性。
4. 测试把版本 1 再交给 `Commit`。已有名字无法再次创建，得到 `session_conflict`。这能防止覆盖，无法撤销另一位写者已经执行的外部动作。

在 [TS `Journal.load` 与 `commit`](../ts/store.ts) 查找同样的发布顺序。尝试用一句话解释为何临时文件和目标文件安排在同一个目录。

## 4　原版 DSH 存的是什么

| 问题 | 原版入口 | 本章的差别 |
| --- | --- | --- |
| 新会话接收什么 | [`static create`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L360-L374) 接收事件种子和存储信息 | 从连续编号的成功回合读取 |
| 再次请求取什么 | [`deriveMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L778-L797) 从当前可见的节点推导消息，感知代次变化 | 普通 CLI 按版本展开消息，不处理表面替换 |
| 什么时候交给后端 | SQLite 插件的 [`append`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/buffer.ts#L35-L55) 和 [`persist`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/buffer.ts#L69-L82) 按批缓冲和写入 | 本章在一次运行成功后才同步尝试发布一个版本 |

原版一次内存事件追加和一次后端持久化可能发生在不同时间。判断恢复能力时要说明模拟的是哪一个断点，不能只看同一进程还能不能读到历史。

## 进阶实作　两个写入者都认领了第 1 版

两个进程各自读到空历史，都准备写 `00000001.json`。在写入前加一次 `Stat` 能防止覆盖吗？在纸上排一次“甲检查、乙检查、甲写、乙写”。最后两个进程都会以为自己成功了。

```sh
go run ./cmd/learn -deep 09
go test -overlay=./_deep09/overlay.json -v ./harness -run '^TestDeep09'
```

编辑 `_deep09/store.go` 的 `Commit`。[本关测试](../go/harness/deep09_test.go) · [运行时原文件](../go/harness/store.go)

起点已经验证会话名和记录本身。读测试里的 `close(start)`，它让两个并发者从同一条起跑线出发。两者持有不同的消息副本，即使知道自己抢输了，也不能改掉赢家的正文。

1. 用 `filepath.Join(j.Root, session)` 选目录，以 `0700` 建立。用 `os.CreateTemp(dir, ".pending-*")` 在同一文件系统创建暂存文件。立刻登记 `defer os.Remove(file.Name())`。先让测试在“重启后看不到赢家”这里停一次，解释读取器为何忽略临时文件。
2. 依次做 `json.NewEncoder(file).Encode(record)`、`file.Sync()`、`file.Close()`。检查每一个结果。即使编码失败也要关闭文件，别用布尔短路跳过资源释放。普通 IO 失败返回 `Code("session_io")`。
3. 用 `os.Link` 把完成的临时文件发布为 `recordName(record.Revision)`。如果 `errors.Is(err, fs.ErrExist)`，返回 `Code("session_conflict")`。另一个进程已经拿到了目标名。为什么不能直接 `Rename`？在允许覆盖目标的平台上，后来者可能把赢家替换掉。
4. 在测试命令里加 `-race -count=20`。观察恰好一个成功、一个冲突，重读只看到赢家，暂存文件已清理。竞态检测检查进程内的数据竞争，目标文件的排他性还靠文件系统语义。这也没有模拟突然断电。

原版 JSONL 的 [`materializeAppendBatch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L191-L201) 在排队前校验并复制事件，再走 `persistContiguous`。比较两者的发布单位。原版在会话持久化链内处理连续事件，本例依赖本地文件系统的硬链接，按成功回合发布。不要拿一次硬链接竞争推导所有后端都能使用这种做法。

## 再造一个故障

仅在测试的 `t.TempDir()` 里，手工增加一个 `.pending-example` 空文件，重读应不受影响。再增加 `00000004.json`，让目录里有 1、2、4，检查 `errors.Is(err, harness.Code("session_corrupt"))`。为什么跳过这个文件继续读 1、2 反而可能让下次提交更危险？

还剩一个盲点。过去一共尝试三次，其中两次失败。既然回放只有成功版本，你靠什么知道另外两次发生过？

[失败用例](../go/learn/09_store_test.go) · [Go 参考实现](../go/learn/09_store.go)

---

[08 换上仓库里的运行时，检查第二次请求](08-trace.md) ← [全书目录](README.md) → [10 模型已经答完，提交却失败了](10-audit.md)
