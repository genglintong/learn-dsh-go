# 340 输出很多时怎样留下最后的故障

安装失败时最有用的一句常在输出末尾。假设包管理器先写 `ab`，再写 `cde`，最后写 `f`。宿主只为诊断预留四个字节。只存最后一块会剩一个 `f`，把所有块一直拼起来又会随着安装时间增长而占用越来越多内存。

在 `go` 目录运行

```sh
go run ./cmd/learn 340
go test -v ./_work -run '^Test340'
```

在 `_work/340_outputtail.go` 补全 `LogSuffix`。先读[用例](../go/learn/340_outputtail_test.go)，再对照[参考实现](../go/learn/340_outputtail.go)。

## 逐次写出缓存内容

| 刚收到 | 内容 | 曾经截断 |
| --- | --- | --- |
| ab | ab | 否 |
| cde | bcde | 是 |
| f | cdef | 是 |

先照表做最简单的版本。每次追加后，如果超出限制，就从末尾往前数四个字节。标志一旦变成真，以后即使只来了一个字节也继续为真。把输入换成中文时，字节边界可能切开一个字符。保留原始字节，展示时再决定怎样解码。

## 进阶实作　跨多次写入保留指定字节数

```sh
go run ./cmd/learn -deep 340
go test -overlay=./_deep340/overlay.json -v ./internal/plugin -run '^TestDeep340'
```

在 `_deep340/package_runner.go` 重建 [`add`](../go/internal/plugin/package_runner.go)，用[进阶测试](../go/internal/plugin/deep340_test.go)检查。

## 单块比整个缓存都大怎么办

进阶实现先裁掉新块自己超出的部分，再从旧缓存前端腾出空间。这样即使子进程一次送来很大的块，也只会把需要的后缀追加进去。测试还在最后给了一个空块，原来的数据和截断标志都不能变。

原版 DSH 的 [`output`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L327-L335) 控制结果里保留的字节数，完整日志另有本地文件。[`armIdle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L405-L417) 在收到新输出时重新计时，避免把长时间持续工作当成挂起。[`drainWithin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L450-L462) 处理子进程退出而管道还有内容的窗口。沿 [Go 的 invokePackage](../go/internal/plugin/package_runner.go) 和 [TS 的 PackageRunner](../ts/plugin-package-runner.ts) 看两种实现。课程把进程输出留在内部做诊断，对外只给退出状态、类别与截断标记，也不保存原始日志。

[339 三个版本同时返回如何保持顺序](339-versionqueue.md) ← [全书目录](README.md) → [341 上一个安装进程真的退出了吗](341-runrecord.md)
