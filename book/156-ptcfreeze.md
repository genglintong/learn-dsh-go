# 156 调用交出去后还能改掉参数吗

## 一行改名会影响已发出的读取吗

变量可以跨段保留了，IO 又提出一个时间问题。把下面几行拆开看。`tools.read` 返回一个将来才会兑现的结果，`await` 才开始等它。两行之间，程序还可以做别的事。

```ts
const arg = {file_path: "price.txt"}
const active = tools.read(arg)
arg.file_path = "later"
inspect((await active).lines[0].text === "7")
```

共享用例只准备了 `price.txt`，里面是一行 7。如果等到执行器出队时才去读原对象，它会找不到名叫 `later` 的文件。正确结果是 `true`。这条故障和机器运行得快慢无关，关键在于哪一刻确定请求的内容。

在 `go` 目录运行

```sh
go run ./cmd/learn 156
go test -v ./_work -run '^Test156'
```

在 `_work/156_ptcfreeze.go` 补全 `FreezeArgs`。先读[用例](../go/learn/156_ptcfreeze_test.go)，再对照[参考实现](../go/learn/156_ptcfreeze.go)。

## 让请求和记录各拿一份

第一步，给参数加一层 `file.path`，复制外层映射后写入内层。浅复制仍会让两个观察者同时看到改名。第二步，在提交请求时将受支持的值编码再解码。现在编辑原对象不再改变请求。第三步，给日志也留一份。设想某个工具把参数里的路径换成绝对路径，复查时仍应知道程序最初写的是什么。

再试 `{file_path:undefined}`。普通的 JSON 编码会丢掉这个键。这次应该在程序一侧拒绝，不要生成工具启动事件。与之对照，`{}` 完全可以传输，宿主拿到它后才发现缺失必填项，因此会多出一对事件。

## 原版 DSH 怎样保留归属

[`snapshotPtcJsonValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/json-wire.ts#L151-L164) 遍历边界上的值。[`jsonNormalizeArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L139-L155) 明确分出执行和记录两份对象。沿着 [`subCallId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L490-L502) 找到外层调用号如何拼成子编号，再看 [`parentCallId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L559-L568) 随启动事件落盘。根、父、子三个字段在本例里只有两个不同的值，仍要各自保存。

## 进阶实作　给一次子调用留下两份快照

```sh
go run ./cmd/learn -deep 156
go test -overlay=./_deep156/overlay.json -v ./cmd/dsh -run '^TestDeep156'
```

在 `_deep156/sdk_ptc.go` 重建 [`programCalls`](../go/cmd/dsh/sdk_ptc.go)，用[进阶测试](../go/cmd/dsh/deep156_test.go)检查。

Go 的 `programCalls` 同时准备执行列表和按编号索引的记录表。对照 [TS 的派发路径](../ts/ptc.ts)与[程序侧快照](../ts/ptc-guest.ts)。试让两个请求复用同一个序号，检查它们是否在触发 IO 前就被拒绝。下一章还会让编号参与额度判断。

[155 程序抛错后还能用上一次的值吗](155-ptcretain.md) ← [全书目录](README.md) → [157 时间预算怎样决定可以调用几次](157-ptclimit.md)
