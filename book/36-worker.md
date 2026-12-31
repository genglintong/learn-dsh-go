# 36 同一份代码，子任务能借用父任务的读取记录吗

现在让 `price` 自己改报价文件。父任务已经读到 `10`，给子任务的要求是“把 10 改成 21”。子任务照办，第一次却收到 `FS_NOT_OBSERVED`。

在第 29 章我们问过“读的是哪一个版本”。这里还差一个维度，**谁读过这个版本**？

## 1　先让两个人碰同一份文件

在 `go` 目录运行，先读 [Test36](../go/learn/36_worker_test.go)，再打开 `_work/36_worker.go`。

```sh
go run ./cmd/learn 36
go test -v ./_work -run '^Test36([^0-9]|$)'
```

把父任务和子任务想成两个 Go 对象。`Versions` 是简化的磁盘，`Seen` 是第 29 章的读取记录。起点把同一个指针返回给调用者。先别改，画下 `lead.Seen` 与 `child.Seen` 分别指向什么。第一次盲改为什么竟然能成功？

只写 `NewWorker`。新建一个 `FileDesk`，版本表仍指向同一个 map，`Seen` 要自己 `make`。把本次允许的写开关和上级引用分别存下来。两层判断在 `EditVersion` 里。先看授权，再去问 `CheckFile`。

| 动作 | 共享项目版本 | 父级已读 | 子级已读 | 应得结果 |
| --- | --- | --- | --- | --- |
| 父级读 | 1 | 1 | 未知 | 得到 10 |
| 子级尝试改 | 1 | 1 | 未知 | `FS_NOT_OBSERVED` |
| 子级读完再改 | 2 | 1 | 2 | 成功，文件是 21 |
| 父级按旧内容改 | 2 | 1 | 2 | `FS_STALE_VERSION` |

如果顺手把 `Versions` 也复制了，最后一行就失去意义。父级看不到子级改过的文件。复跑两个测试，再打开[Go 参考实现](../go/learn/36_worker.go)，逐个字段解释为什么共享或独立。这个小例子按顺序调用 map，真正并发读写要交给下面的项目锁。

## 2　原版的文件工具到底交给了谁

原版 DSH 的 [`applyChildComposition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/child-agent.ts#L185-L202) 有独立预设和跟随创建方两条路径。原来的课程版为免把父级工具整包交出去，子任务工具表提前返回了。即使补丁已经配置了 `tool-fs`，模型也看不到 `write`。这是我们准备下一章的崩溃实验时发现的。

现在从 [Go 的 toolRegistry](../go/cmd/dsh/sdk_session.go) 进去。子任务从空表开始，按配置挂控制工具与文件工具。再进 [projectFiles](../go/cmd/dsh/sdk_files.go)，留意两个地址。

```go
files := project.Session{Store: &s.runtime.files} // 这里只展开待比较的字段
if s.runtime.observeFiles {
    files.Observed = &s.observations
}
```

第一处跟着 SDK 进程，第二处跟着这个会话。对照原版 [`ObservedStateGate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-observation-policy/src/index.ts#L21-L42) 的 `owner`，它从执行者取 `agent.session`，然后才查具体文件。[`requirePresent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-observation-policy/src/index.ts#L78-L98) 再检查这个持有者上一次看见的情况。TS 在 [sessionTools](../ts/sdk.ts) 传入共享的 `route.files` 和当前对象的读取记录。

## 3　权限要在什么时刻保存

想象父任务处在只读模式。派发后立即退出，下一次启动时主程序换了一份默认配置。子任务继续执行时应该从哪里知道自己当初拥有哪些权限？

原版先用 [`captureDelegatedPolicyOverrides`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/child-agent.ts#L236-L255) 捕获派发时的覆盖值，再通过 [`appendDelegatedPolicyOverrides`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/child-agent.ts#L257-L278) 写进子任务自己的日志。按以下顺序查临时 V4 文件，第一行是头，之后才是事件。

1. `subagent/descriptor` 标明是哪种孩子。`model/selection` 说明用哪个模型。
2. 如果上级明确覆盖了沙箱模式，就记一条 `sandbox/mode`。只配置部署默认值的情况不凭空补一条同名覆盖。
3. 有审批服务时记 `approval/policy`，来源是 `delegation`，值是 `never`。这表示遇到需要提问的审批会拒绝，不能把它读成所有写入自动获得同意。
4. 某些预设还记录 `permission/preset`。本次对照里，自定义的只读和项目可写预设都只带具体限制。全权限预设多出预设身份。随后才是第一条输入。

旧 Go 在创建子任务时先套了根会话的权限初始化，导致描述符不再是第一个事件。改后 [spawnChild](../go/cmd/dsh/sdk_spawn.go) 在持有父锁时取快照，[权限回放](../go/cmd/dsh/sdk_permissions.go) 读自己的事实，不重新执行根的初始化。TS 在第一次异步打开之前调用 [delegationSettings](../ts/sdk-permissions.ts)。

课程端还把父级当前只读状态作为额外防护。原版保存的是派发当时的快照。父级事后切换时，两者没有宣称完全相同。原版同一实验还可见 Bash。课程的委派工具受[深度配置](114-depth.md)约束，文件工具不会附带 Bash 权限，自动审批集成也没有在这组自定义预设中验证。

## 进阶实作　让同一把锁保护两份观察记录

```sh
go run ./cmd/learn -deep 36
go test -overlay=./_deep36/overlay.json -v ./cmd/dsh -run '^TestDeep36([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep36_test.go)先查两端是否共用 `Store`，再查 `Observed` 是否独立。构建 `Current` 回调时要在每次访问时读取当前会话的目录。取两把锁时沿用消息交付的父级在先、子级在后，别让读文件和派消息相互等待。

回到仓库根目录。以下代码会用临时项目跑两条工具链。先看两个会话的工具表，再看实际文件。只读补丁还会让模型故意调用一次未开放的 `write`，磁盘上不能出现新文件。

```sh
npm run build
node --test --test-name-pattern='SDK family' tests/contract.mjs
```

[官方程序对照](../docs/original-dsh.md#进程退出时的交接)要额外提供同版本的权限插件。不要把“没有挂载 write”推导为所有外部命令都处于文件系统沙箱内。

[35 只写下一半输入，再重启一次会怎样](35-prefix.md) ← [全书目录](README.md) → [37 文件已经改过，工具结果却没有留下](37-outcome.md)
