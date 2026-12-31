# 80 两个孩子抢一张卡，锁到底放在哪里

两个人都在第一版上认领，结果两份回执都是成功。打开最终文件，里面却只有一个负责人。第 76 章的判断已经全写对了，问题还可能出在哪里？

## 第一步　先把失败排成一条时间线

在 `go` 目录运行

```sh
go run ./cmd/learn 80
go test -v ./_work -run '^Test80'
```

在 `_work/80_shared.go` 补全 `Take`。先读[用例](../go/learn/80_shared_test.go)，再对照[参考实现](../go/learn/80_shared.go)。

设想两个 goroutine 分别读出 `Current`，在各自的锁里做检查。取出卡片时还没人提交。

| 时刻 | price | stock |
| --- | --- | --- |
| 1 | 读 v1，检查通过 | |
| 2 | | 读 v1，检查通过 |
| 3 | 保存 v2，回复成功 | |
| 4 | | 保存另一份 v2，也回复成功 |

只给写入器加锁能排好后两步的先后，无法撤销第二步用过的旧事实。给两个孩子分配两把锁也没有帮助。两个调用都得拿到同一份 `*SharedDesk`，在读当前版本之前就进入临界区。

## 第二步　让写入结果决定何时发布

1. 在 `Take` 入口加锁，用 `defer` 归还。不要按值复制装有 `sync.Mutex` 的结构体。
2. 在锁内调用 `ClaimTicket`。过期立即返回，确保第二个竞争者不会触发存储。
3. 把候选快照交给 `Store`。练习的故障发生在保存前，失败就返回 `UNCONFIRMED`，让下一位读到旧版本。
4. 成功才赋值给 `Current`，然后返回。用下面的命令重复调度。谁先取得锁都可以，结果总数必须固定。

```sh
go test -race -count=20 ./_work -run '^Test80'
```

正常写入时只有一份成功和一份过期，总共保存一次。阅读器固定先后顺序，切换到“第一次写入失败”，第二人以 v1 认领仍有机会成功。真实文件系统如果只回报写入结果不明，不能由此推断一定没有保存。

## 第三步　原版 DSH 怎样排队

[`transact`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/journal.ts#L45-L55) 把每个根会话的最后一项操作保存在一张表里。后来的操作排在前一项后面，前一项失败也能接着执行。旧操作只有发现自己仍是队尾才能清理这个表项，避免意外移走已经排上的下一项。

等候期间，调用者可能已经离开。看 [`rootOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-board.ts#L222-L231) 的位置，再跟到 [`appendAndFlush`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/journal.ts#L63-L75)。原版先追加内存事件，再要求持久化监听者确认。刷盘未确认时新卡可能已经可见，收到 `TEAM_TASK_PERSISTENCE_UNCONFIRMED` 要先重读。课程里任务板在存储返回成功后才接纳候选，失败窗口的内存可见性有差别。恢复后 [`revision`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/projection.ts#L130-L149) 还会检查每张卡是否逐版衔接。

## 进阶实作　从在线成员走到根日志

```sh
go run ./cmd/learn -deep 80
go test -overlay=./_deep80/overlay.json -v ./cmd/dsh -run '^TestDeep80'
```

在 `_deep80/sdk_team.go` 重建 [`runTeam`](../go/cmd/dsh/sdk_team.go)，用[进阶测试](../go/cmd/dsh/deep80_test.go)检查。

在 [Go 的 runTeam](../go/cmd/dsh/sdk_team.go) 里先回到根，取得根的锁，验证活跃成员，再把回调交给 `Board.Execute`。调用 `recordLocked` 时已经持锁，若绕回一个重新请求同一把锁的入口，程序会卡住。[TypeScript 的 SDK](../ts/sdk.ts) 把操作交给根上的 `withDirectory`，用异步队列串行化，等待 [TeamBoard.run](../ts/team-board.ts) 完成。

进阶测试会启动两次独立的 SDK 进程。先用主会话创建 v1，让子任务认领成 v2，关闭。重开后再读应得到负责人 `price`。拿 v1 请求完成必须失败，换成 v2 才能看到 v3，负责人仍保留。只看最后的“完成”会漏掉中间那个旧版本请求。

再打开[共享契约](../tests/sdk-team.mjs)，找两个孩子都抵达才放行的那道屏障。它让两份请求基于同一版，专门检验开头的竞争。三端跑法在[原版对照](../docs/original-dsh.md#共享任务板与并发认领)。

[79 翻到第二页，为什么又看到同一张任务卡](79-taskpage.md) ← [全书目录](README.md) → [81 同一条命令，为什么有时能转后台](81-jobslot.md)
