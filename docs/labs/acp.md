# 用编辑器协议批准一张收据

[433–442 章](../../book/433-acphello.md)围绕一个任务展开。收银员希望把总价 36 保存到 `receipt.txt`。编辑器连接一个只读 Agent，模型提出一次写入请求，操作员决定要不要放行。你能从终端证明“确认前磁盘上还没有文件”吗？

## 1　先跑一个纯 Go 的编辑器

在仓库根目录执行下面的命令。只需要 Go 和本机回环网络。测试自己创建一次性店铺，不读你的会话，不向外部模型发请求。

```sh
(cd go && go test -count=1 -v ./cmd/dsh -run '^TestEditorReceipt$')
```

[测试程序](../../go/cmd/dsh/acp_lab_test.go)同时扮演两个角色。父进程充当编辑器，经标准输入输出启动新的 CLI 子进程。回环 HTTP 服务充当模型，第一次要求调用 `write`，第二次根据真实的工具返回值回答。子进程自己走 [CLI](../../go/cmd/dsh/main.go)、[应用配置](../../go/profiles/catalog/acp-app.yml)、[连接](../../go/internal/acp/server.go)和[会话](../../go/cmd/dsh/sdk_acp.go)。写入发生在真正的临时目录。测试落盘检查后自动清理。

先遮住最后两列。假如用户拒绝，在工具卡片变红以后，还能收到助手的下一句话吗？

| 选择 | 收到反向请求前 | 回复后 | 回合结果 | 文件 |
| --- | --- | --- | --- | --- |
| 允许一次 | 用量、工具进行中 | 工具完成、答复、用量 | end_turn | 36 |
| 拒绝一次 | 用量、工具进行中 | 工具失败、答复、用量 | end_turn | 缺席 |
| 取消当前请求，随后才允许 | 用量、工具进行中 | 工具失败 | cancelled | 缺席 |

一次拒绝会成为工具的错误结果。模型还能根据它回答。取消意味着结束这次请求。上表的次序约束针对这个脚本模型，一般模型还可能连续请求更多工具。

## 2　从管道走到文件

1. 找到 `TestEditorProcess`。子进程用 `--profile acp` 启动，标准输出是按行分帧的 JSON-RPC。不能把调试文字混进这条管道。第一个请求只问能力，第二个请求才创建会话。
2. 在 `server.begin` 标出接纳检查的临界区。标记好当前请求才启动 goroutine。如果先启动再标记，后一个请求可能在空窗期进入同一会话。
3. 走到 `acpAgent.Prompt`，跟踪内容校验、附件发布和收件箱。会话接纳消息以后，脚本模型才有机会收到输入。模型要求写入不会直接得到文件句柄。
4. 在 `requestApproval` 找到反向请求。外层的 3 是客户端请求编号，`save` 是本次工具调用标识，反向请求还有它自己的编号。这三者虽然都属于同一轮，不能互换。此刻测试先执行 `os.Stat`，再决定怎样回答。
5. 在 `server.receive` 追踪一次消费。收到允许后只有当前工具可以尝试写。拒绝和取消也需要唤醒在等候的 goroutine。观察哪一个分支会要求模型再次采样。
6. 最后看 `observe` 和 `record.close`。请求结束时工具卡片先有终态，关闭后再检查文件。读取通知、观察模型回执和检查实际文件分别验证三个层面。

## 3　故意改坏一处

以下实验使用练习副本。第一次执行时预期在 `TestDeep440Reply` 的等待表断言失败。若已经有自己的练习，生成器会保留作答。

```sh
cd go
go run ./cmd/learn -deep 440
go test -overlay=./_deep440/overlay.json -run '^TestDeep440' ./internal/acp
```

补全 `_deep440/server.go` 的 `receive` 后再跑一次。然后把同一份 overlay 交给真正的命令行实验。

```sh
go test -overlay=./_deep440/overlay.json -v -count=1 ./cmd/dsh -run '^TestEditorReceipt$'
```

现在只把允许选项的比较值改为 `allow`，再重跑。正确的客户端交回 `allow-once`，原本应完成的写入会进入拒绝分支。修好后再试着让重复回复被消费两次，回到单元测试看为什么需要删除等待表里的键。这样一次实验可以分别定位路由错误与重复消费。

## 4　用官方客户端交叉验证

回到仓库根，准备 Node 依赖并构建。Go 与 TypeScript 都接受相同的客户端请求，彼此没有运行时调用。

```sh
npm ci
npm run build
node --test --test-name-pattern='^DSH acp ' tests/contract.mjs
```

[同一组测试](../../tests/applications.mjs)既有手写帧，也有 `@agentclientprotocol/sdk` 的 `ClientSideConnection`。前者能故意返回未知的选项、迟到的答复和错误的工作目录。后者验证客户端库能识别握手、配置、更新、审批、列表和恢复。只跑其中一项的命令如下。

```sh
node --test --test-name-pattern='^DSH acp .*published ACP SDK' tests/contract.mjs
```

手头若已安装固定版本原版 CLI，可在同一条命令显式提供两个路径。分别指向可以运行原版的 Node 可执行文件和原版 npm 包内的 `lib/bin.js`。未设置时只跑两个课程实现。原版源码引用由 `npm run compare:book -- "$DSH_SOURCE"` 另行校验，`DSH_SOURCE` 指向含固定提交的 Git 仓库。

```sh
DSH_TEST_PROJECT_NODE="$NODE_FOR_ORIGINAL" DSH_TEST_PROJECT_BIN="$ORIGINAL_CLI" \
  node --test --test-name-pattern='^DSH acp ' tests/contract.mjs
```

运行 `drains a pending` 场景时先不回答反向请求。分别发取消通知和关闭请求，再送迟到的允许，最后重新提示。检查没有残留写入。`retains typed` 场景使用合成的内容标记，检查助手块和文本块类型以及提供商私有字段的边界。

## 5　回到原版读三个分叉点

- [握手](../../book/433-acphello.md)和[目录](../../book/434-acpdir.md)区分连接级能力、会话级工作区和恢复时的占用检查。原版动态查询附件与模型服务，课程配置只覆盖可取得的目录。
- [审批](../../book/440-acpreply.md)及[事件](../../book/441-acpfeed.md)区分 RPC 回复与界面通知。对照 [TS 连接](../../ts/acp.ts)和[通知转换](../../ts/acp-updates.ts)，找出 Promise 和 Go channel 分别在哪里解除等待。
- [取消](../../book/442-acpdrain.md)比较原版的子树与队列收尾。这里验证的是指定交互、临时文件和原版 CLI。没有启动某一款商业编辑器，也没有调用付费模型。
