# 439 这次打开店铺才挂载库存工具

同一编辑器开了两个标签页。收银员要查库存，复核员只看订单。两人都打开相同的工作目录。假如把库存工具挂在整个进程的全局表上，第二个标签页的下一次模型请求也会看到它。

ACP 负责编辑器与 Agent 的连接。MCP 则负责 Agent 怎样连接外部工具。今天把这两层接在 `session/new` 的 `mcpServers` 参数处。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 439
go test -v ./_work -run '^Test439'
```

打开 `_work/439_acpmount.go`，补全 `DeskMounts`。先读[测试输入和预期](../go/learn/439_acpmount_test.go)，再核对[参考实现](../go/learn/439_acpmount.go)。

## 第七步　先产生可执行的清单

1. 让每次调用拥有新建的 `seen` 和 `out`。基础题已把服务名规范好。检查名字是否重复后再处理传输属性。
2. stdio 用子进程的标准输入输出。启动命令必须是绝对路径，工作目录取这次会话的 `cwd`。即使进程在另一个目录启动，工具也应看到当前店铺。
3. HTTP 工具要求绝对 HTTP(S) URL。把外部标记 `http` 转成内部 `streamable-http`，移除只对本地进程有意义的目录。
4. 只有整个数组转换完成后，调用者才可以逐个启动。进阶题增加头字段和环境项检查。相同名字的 HTTP 头要按大小写无关的方式检测冲突。

## 用反例检查实现

给第一项填写合法的库存工具，给第二项填旧式 `sse` 传输。如果在循环里边校验边启动，会留下一个无人管理的进程。把转换提取为没有外部 IO 的函数，错误时返回空计划。

这个分离解决的是配置错误。如果两个配置都正确，而第二个进程真正启动失败，还要靠会话生命周期释放第一个进程。不要把这两类失败写成同一条测试。

## 原版 DSH 怎样处理这一步

- [`mountAcpMcpServers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/mcp.ts#L26-L33)　观察原版在哪里完成整数组转换，又在哪里真正逐个挂载。这里先只产生计划。
- [`resolveMcpConfigs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/mcp.ts#L36-L59)　查看名字规范化后的去重与绝对命令检查。工作目录来自会话，不取自调用进程的当前目录。
- [`assertHttpUrl`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/mcp.ts#L60-L73)　只允许绝对 HTTP 或 HTTPS 地址，转成内部 streamable-http 传输。旧传输和本地命令不能混用。

原版在当前 Agent 的上下文挂载 MCP 客户端。Go 的 `Servers` 适配既有的 MCP 配置检查，把这次连接的参数交给 `Activation`。TS 在 `servers` 建好同等清单。每次恢复可由编辑器重新声明外部服务，不把子进程环境当作模型上下文。

## 进阶实作　这次打开店铺才挂载库存工具

```sh
go run ./cmd/learn -deep 439
go test -overlay=./_deep439/overlay.json -v ./internal/acp -run '^TestDeep439'
```

编辑 `_deep439/mcp.go` 中的 `Servers`。检查[进阶断言](../go/internal/acp/deep439_test.go)，再对照 [Go 运行时](../go/internal/acp/mcp.go)和 [TypeScript 的 `servers`](../ts/acp-input.ts)。

这里的单元测试故意给出一个未落盘的绝对命令。生成计划应该成功，它不会试图执行文件。回到仓库根执行 `node --test --test-name-pattern='^DSH acp .*MCP transports' tests/contract.mjs`，这次真正启动样例库存工具。在第一条请求找 `mcp__stock__lookup`，核对数量 3 得到 21，再确认第二个标签页的工具表里没有这个名字。

[438 切换模型后推理档位该跟谁走](438-acpchoice.md) ← [全书目录](README.md) → [440 等待写入审批时谁来读下一行](440-acpreply.md)
