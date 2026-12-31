# 413 诊断只留四字节为什么终端能看到整段

安装进程已经运行。诊断记录只需要最后四个字节，终端用户却想看到完整输出。如果只把最后四个字节交给终端，长进度行的前半段就再也找不回来了。反过来，每次把整个历史缓冲重新打印，又会得到重复输出。

先不写子进程，把一段正在到达的数据喂给两个不同的接收端。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 413
go test -v ./_work -run '^Test413'
```

打开 `_work/413_livetail.go`，补全 `ObserveProcess`。先读[测试输入和预期](../go/learn/413_livetail_test.go)，再核对[参考实现](../go/learn/413_livetail.go)。

## 同一个分片有两个去处

初始尾部是 `ABC`，本次读到 `DE`，上限为四字节。

| 计算 | 结果 |
| --- | --- |
| 旧数据还能保留多少 | `4 - len("DE") = 2` 字节 |
| 从旧尾部截取 | `BC` |
| 新尾部 | `BCDE` |
| 此次交给终端 | `DE` |

1. 令旧数据剩余额度为 `max(0, limit-len(chunk))`。如果新块已经装满整个预算，就完全丢弃旧块。
2. 新建一个切片保存尾部，避免引用后续会被复用的读缓冲。对很长的单块只取末尾所需字节。
3. 若 `live` 非空，传入完整的 `chunk`。短写且没有显式错误时，把它转换成 `io.ErrShortWrite`。没有实时接收端时，仍要留下诊断尾部。

预算是字节数。一个“响”通常以三个 UTF-8 字节编码。如果切点落在汉字中间，尾部可能单独无法解码。它用于有界诊断，读者看到的完整输出走另一条路径。

## 用反例检查实现

把第 3 步改成 `live.Write(tail)`。第一次就会观察到 `BCDE`，把旧输出重复了一遍。再用 `响响DONE` 作为单个分片，尾部只有 `DONE`，终端必须得到整个分片。最后让 stdout 和 stderr 同时写到同一个 `bytes.Buffer`。这个类型不保证并发写安全，进阶代码要用同一把锁。

## 原版 DSH 怎样处理这一步

- [`append`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L327-L336)　查看合并缓冲区如何以字节为单位截取末尾，考虑单个分片已经大于预算时旧内容能留下多少。
- [`stdout`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L386-L397)　原版命令行直接继承输出流，服务路径自行读管道。找出何时可以将完整输出交给终端。
- [`collect`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L414-L424)　跟随活动计时、日志写入、输出回调和尾部更新的先后关系，确认转发时用的是哪一块字节。

原版命令行会直接继承进程输出，服务调用才读取管道、维护有界尾部和日志。课程复用受控的子进程执行器，两种模式都收集尾部，只有本机命令行的主操作附带实时接收端。预查和恢复没有这个接收端。课程不把子进程的完整原文写到日志文件。

## 进阶实作　诊断只留四字节为什么终端能看到整段

```sh
go run ./cmd/learn -deep 413
go test -overlay=./_deep413/overlay.json -v ./internal/plugin -run '^TestDeep413'
```

编辑 `_deep413/package_runner.go` 中的 `sink`。检查[进阶断言](../go/internal/plugin/deep413_test.go)，再对照 [Go 运行时](../go/internal/plugin/package_runner.go)和 [TypeScript 的 `collect`](../ts/plugin-package-runner.ts)。

用 `go test -race ./internal/plugin -run '^TestDeep413'` 跑一次并发断言。`order-123`、`XY`、`4` 分别走标准输出、标准错误、标准输出。四字节上限下，两条尾部分别是 `1234` 和 `XY`，合流为 `3XY4`。活跃通知使用容量为一的通道，前一条尚未消费时也不能阻塞读管道。判断并发输入要以实际读取次序为准，不要预设两个系统管道的全局时间顺序。

[412 查不到版本时为什么还可能继续安装](412-precheck.md) ← [全书目录](README.md) → [414 为什么先找到一个普通包就不再找插件](414-hostlookup.md)
