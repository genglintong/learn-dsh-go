# 159 同一份读取结果，为什么有两种样子

## 为什么不能对屏幕上的一行直接做乘法

第 152 章里你看到文件 `price.txt` 的首行是 7。工具的可读预览却带着行号，像 `1: 7`。把整行交给 Go 的 `strconv.Atoi` 会失败。去找第一个数字又只拿到 1。更麻烦的是，文件本身也可以有冒号。

先把程序写成两行，再决定它向宿主要什么。

```ts
const p = await tools.read({file_path:"price.txt"})
inspect(p); inspect(Number(p.lines[0].text) * 6)
```

第一处展示给人看，需要能定位行。第二处从结构化数据里取值，拿到纯数字 7。两处用的是同一个读取结果，所以只应产生一对子调用事件。

在 `go` 目录运行

```sh
go run ./cmd/learn 159
go test -v ./_work -run '^Test159'
```

在 `_work/159_ptcvalue.go` 补全 `ReadValue`。先读[用例](../go/learn/159_ptcvalue_test.go)，再对照[参考实现](../go/learn/159_ptcvalue.go)。

## 分开三个不同的状态

1. 正常行。练习把数量 7 乘单价 6。留下原来的预览，同时返回有效整数。零也可能是合法的价格，不能拿它当失败标记。
2. 文件存在，内容却是 `six`。读取已经成功，转换失败。保留预览，交给程序决定下一步怎样向人说明内容不符合要求。
3. 文件根本不存在。正常值通道没有数据，程序捕获 `ToolCallError`，通过 `toolName` 找到失败的工具。子记录仍然保留 `FS_NOT_FOUND`，便于定位。

## 原版 DSH 怎样让一个值有两种读法

沿 [`settle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L510-L524) 看成功值和用于展示的块怎样一起返回。到 [`PtcInspectableValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L633-L648)，只有值是对象、展示全是文字时，才包装成可以单独观察的结果。[`ToolCallError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ts-types.ts#L326-L331) 描述另一条分支。程序可以捕获工具错误，决定是否继续执行。

## 进阶实作　分开计算值、展示内容和错误

```sh
go run ./cmd/learn -deep 159
go test -overlay=./_deep159/overlay.json -v ./cmd/dsh -run '^TestDeep159'
```

在 `_deep159/sdk_ptc.go` 重建 [`programReply`](../go/cmd/dsh/sdk_ptc.go)，用[进阶测试](../go/cmd/dsh/deep159_test.go)检查。

在 Go 的 `programReply` 里先处理错误，再分读图、结构化结果和普通文字。对照 [TS 的回填处理](../ts/ptc.ts)和[解释器的展示逻辑](../ts/ptc-guest.ts)。用共享用例中缺参数、文件不存在这两个读取请求试一遍。程序捕获到相同错误类，日志里却能区分失败原因。其他工具的结构值还要逐项对照，不能从 `read` 外推全部工具。

[158 两个读取同时出发，哪个先交付](158-ptcready.md) ← [全书目录](README.md) → [160 输出预算还剩几个字节](160-ptcbytes.md)
