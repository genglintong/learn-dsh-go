# 76 两个成员同时认领，会看到哪一种失败

`price` 和 `stock` 都看到了第一版的 `task-1`。他们没有恶意，只是恰好都先做了“核对总价”。即使每次写文件都有锁，只要第二个人没核对自己依据的版本，仍然可能收到两份成功回执。

## 第一步　把你看到的版本带回去

在 `go` 目录运行

```sh
go run ./cmd/learn 76
go test -v ./_work -run '^Test76'
```

在 `_work/76_claim.go` 补全 `ClaimTicket`。先读[用例](../go/learn/76_claim_test.go)，再对照[参考实现](../go/learn/76_claim.go)。

把 `Ticket` 看成一张拍过照的卡。`Revision` 是每次成功修改才增加的序号。每次更新时附上照片上的序号，交给保存原件的人确认。在模型调用里，一次认领大致长这样。

```json
{"task_id":"task-1","expected_revision":1,"action":"claim"}
```

里面没有“我是谁”。发请求的成员由会话决定。允许模型自填身份会让一个普通成员冒充负责人。注意这一章只写判定函数。把检查与提交保护在同一个临界区的工作留到第 80 章。

## 第二步　让两次拒绝给出不同的下一步

| 到达的请求 | 当前卡片 | 练习回执 | 应采取的动作 |
| --- | --- | --- | --- |
| price 依据 v1 认领 | v1，待办，无人 | OK | 保存 v2，进入执行中 |
| stock 依据 v1 认领 | v2，price 在做 | STALE | 先读最新卡片 |
| stock 依据 v2 认领 | v2，price 在做 | OWNED | 换一张卡或协调改派 |
| price 再认领 v2 | v2，price 在做 | BLOCKED | 继续工作，无需重复认领 |

先不写成功路径，把过期、已删、已经交给别人、状态不对或有阻碍依次挡掉。每次都把 `current` 原样返回。最后才在值拷贝上改负责人、状态、版本。试着交换前两条判断，让已经删除的 v2 接到一份针对 v1 的请求，看哪一条断言先变红。

Go 把结构体按值传进函数。这里的数字、布尔值和字符串足够简单。下一章会遇到切片，复制一个切片头不会复制底下那一片数组，需要另外考虑什么时候能写。

## 第三步　读原版 DSH 的错误优先级

[`expectedRevision`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-board.ts#L124-L139) 发生在分派动作之前。模型见到的是 `TEAM_TASK_STALE_REVISION`。接下来 [`claim`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-board.ts#L142-L156) 比较当前成员和卡片上的负责人，重读再认领得到的正式原因是 `TEAM_TASK_ALREADY_CLAIMED`。即使身份合适，[`taskReady`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-view.ts#L22-L24) 仍会逐项检查前置工作。这里的练习把检查结果压成了一个布尔值。

## 进阶实作　补完整张状态转换表

```sh
go run ./cmd/learn -deep 76
go test -overlay=./_deep76/overlay.json -v ./internal/team -run '^TestDeep76'
```

在 `_deep76/action.go` 重建 [`update`](../go/internal/team/action.go)，用[进阶测试](../go/internal/team/deep76_test.go)检查。

[Go 的动作判定](../go/internal/team/action.go)和 [TypeScript 的 update](../ts/team-board.ts)都先得到现有卡片，再构造下一份快照。用下面四组输入检查八个动作。

| 动作 | 需要核对的边界 |
| --- | --- |
| `claim`、`release` | 认领要待办且前置工作完成。释放要执行中，清空负责人后回到待办 |
| `edit`、`set_dependencies` | 更新文本与替换依赖列表是两个入口，显式空列表可以撤销依赖 |
| `complete`、`reopen` | 完成只接受执行中的卡，保留负责人。重开已完成卡时清掉负责人 |
| `reassign`、`delete` | 改派属于组长，去掉目标可以收回任务。有依赖方时不能删除前置卡 |

从 [`reopen`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-board.ts#L182-L191) 反推为什么完成时仍要记住负责人。再从 [`resolveAssignee`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-board.ts#L192-L206) 跟一次组长改派。除了可见的名字，还要验证这是同一任务板下可继续工作的成员。进阶测试让普通成员尝试越权完成，又让负责人尝试改派。记录两种失败的错误码，检查两次拒绝都没有让 v2 前进。

[75 分支有历史，为什么没有旧团队的任务板](75-teamflag.md) ← [全书目录](README.md) → [77 前置任务也在等我，怎么找出那个环](77-blockers.md)
