# 440 等待写入审批时谁来读下一行

在只读模式下，模型请求额外授权，把总价写入收据。编辑器发出的 `session/prompt` 还在等答复，此时服务端反过来发 `session/request_permission`，要编辑器决定是否准许这次写入。

如果唯一的读循环在执行 `Prompt` 并等待点击事件，点击结果即使已经到达标准输入，也没有人会读它。把超时从十秒改成一分钟，只会让这次等待更长。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 440
go test -v ./_work -run '^Test440'
```

打开 `_work/440_acpreply.go`，补全 `AnswerOnce`。先读[测试输入和预期](../go/learn/440_acpreply_test.go)，再核对[参考实现](../go/learn/440_acpreply.go)。

## 第八步　画出两条方向相反的请求

| 顺序 | 方向 | 标识与动作 |
| --- | --- | --- |
| 1 | 编辑器 → 服务端 | 请求 7 开始一轮 |
| 2 | 服务端 → 编辑器 | 通知工具 save 正在运行 |
| 3 | 服务端 → 编辑器 | 反向请求 r1，关联工具 save |
| 4 | 编辑器 → 服务端 | 答复 r1，值为 allow-once |
| 5 | 服务端 → 编辑器 | 通知 save 的执行结果，最后答复 7 |

用 `map` 先模拟两条等待中的请求。以 `r1` 查出 `save`，立即删除这一个键，再解释选择。删掉的作用是把一条回复的消费权交给唯一的等待者。`r2` 即使也想写文件，仍要独立等待。

## 用反例检查实现

先让未知选项等同允许。测试把 `always` 送入这条分支，读者就能看到未提供的第三种权限被凭空创造出来。再去掉 `delete`，连续送两遍同样的回复。第二次还会返回 save，说明授权被重复消费了。

协议上的“关闭弹窗”与“拒绝”也要区分，两者都不能开始写入。

## 原版 DSH 怎样处理这一步

- [`drainUpdates`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L155-L165)　原版等待已经排队的更新完成。对照工具调用编号和反向请求编号，解释各自关联的对象。
- [`requestPermission`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L165-L172)　检查配置里实际提供的两个选项。回包只有一次用途，思考按工具名匹配会把哪个请求唤醒。
- [`optionId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L172-L176)　区分用户取消、选中允许一次和其余值。找出原版哪一条分支阻止默认放行。

原版的连接库负责关联反向请求，应用在发送前等待工具更新排空。Go 在 `begin` 启动独立 goroutine，`requestApproval` 先登记容量为 1 的 channel，再输出请求并释放互斥锁。`receive` 只接收同编号的第一条回复。TS 用按编号索引的 Promise 等待者完成同样交接。

## 进阶实作　等待写入审批时谁来读下一行

```sh
go run ./cmd/learn -deep 440
go test -overlay=./_deep440/overlay.json -v ./internal/acp -run '^TestDeep440'
```

编辑 `_deep440/server.go` 中的 `receive`。检查[进阶断言](../go/internal/acp/deep440_test.go)，再对照 [Go 运行时](../go/internal/acp/server.go)和 [TypeScript 的 `permission`](../ts/acp.ts)。

进阶测试同时观察两个 channel 的长度和等待表剩余的键。把 `receive` 写成先发送再释放锁时，想想没有缓冲会发生什么。最后在仓库根执行 `node --test --test-name-pattern='^DSH acp .*published ACP SDK' tests/contract.mjs`。官方客户端在决定前确认文件缺席，准许后才读到 36。这条文件证据比界面的“允许”按钮更接近用户实际需要。

[439 这次打开店铺才挂载库存工具](439-acpmount.md) ← [全书目录](README.md) → [441 编辑器为什么先收到一次用量更新](441-acpfeed.md)
