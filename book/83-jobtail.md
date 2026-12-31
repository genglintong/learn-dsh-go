# 83 只剩八个字节，哪些输出真的丢了

价格命令持续写日志。给内存分配 8 字节，收到 `0123456789` 和 `ABCDEF`。你预计最后留下 `89ABCDEF` 吗？先打开阅读器切换“分批写入”和“合成一批”。两次总共都是 16 字节，留下的内容却不一样。

## 第一步　用三张纸片模拟一次轮询

在一张纸上写 `0123456789`，先拿掉开头的 `01`。它是唯一一批，允许在块内裁剪。另一张写 `ABCDEF`，现在总量 14。先拿掉最旧的整张，剩 6 字节就停下。哪怕还有 2 字节余量，也不把已经丢弃的纸片重新拼回去。

把两次写入合在一张纸上再做一次。此时只有一批，所以 8 字节预算能留下 `89ABCDEF`。这里的批次取决于读取端的采样。一次 `printf` 不保证对应一次管道读取。三端实验使用文件把两次输出隔开，给中间一次采样留出时间。

在 `go` 目录运行

```sh
go run ./cmd/learn 83
go test -v ./_work -run '^Test83'
```

在 `_work/83_jobtail.go` 补全 `KeepOutput`。先读[用例](../go/learn/83_jobtail_test.go)，再对照[参考实现](../go/learn/83_jobtail.go)。

## 第二步　让切口落在一个汉字里面

`甲乙丙` 的 UTF-8 编码共 9 字节。预算 8 时，从第二个字节开始看会遇到 `甲` 的中间部分。用 `len` 计算字节长度，确定候选切点，再逐字节跳过不能作为字符开头的字节，留下 `乙丙`。如果预算只有 2，连最后一个字都放不下，应当报告丢失并交付空串。

先尝试对所有输入都做 `strings.Join` 后切尾。第一组例子会失败。把“丢掉旧批次”和“截断唯一剩余块”写成两个分支，再比较原切片，保证这次检查没有改写调用者持有的历史。

## 第三步　从原版 DSH 追到输出的两个上限

1. [`startPump`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/pump.ts#L53-L83) 给标准输出和标准错误单独保存位置，每轮先后读取，结算时再读一次。跨通道的先后次序可能受轮询周期影响。
2. [`trim`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/ring.ts#L76-L96) 在内存中优先移除整批，最后才调用 [`utf8Tail`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/ring.ts#L27-L36)。一旦发生缺口，调用者需要知道之前有内容丢失。
3. 管道自己的尾部又有单独的上限。超过后可以把完整内容留在权限受限的文件中。继续超过磁盘上限就走 [`discardSpill`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/output.ts#L230-L248)，撤回不再完整的文件。这跟第 63 章在模型工具结果层做的分页有不同的生命周期。

[Go 的 stream.pull 和 delta.trim](../go/internal/jobs/output.go)负责不同层。试着把第一层的 `MaxOutput` 改小、第二层的 `Retain` 改大，你仍然可能看到丢失标记。对读 [TS 的 StreamTail 和 OutputDelta](../ts/jobs-output.ts)，观察指向完整文件的路径怎样与内存块分开保存。

## 进阶实作　按批次和字节裁剪尾部

```sh
go run ./cmd/learn -deep 83
go test -overlay=./_deep83/overlay.json -v ./internal/jobs -run '^TestDeep83'
```

在 `_deep83/output.go` 重建 [`trim`](../go/internal/jobs/output.go)，用[进阶测试](../go/internal/jobs/deep83_test.go)检查。

加一条测例，让 `甲` 的前两个字节和最后一个字节分属两轮。第一轮只交付已经完整的字符，第二轮再合起来。`TestDeep83RuneAcrossPolls` 就在验证这件事。课程端用单独的私有临时目录保存完整流，成功的完整文件可以跨命令读取，实验结束后由临时项目清理。

[82 超时后再执行一遍，会多写一笔吗](82-handoff.md) ← [全书目录](README.md) → [84 连续读三次，为什么第二次没有新输出](84-jobcursor.md)
