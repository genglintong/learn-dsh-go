# 178 看两次进度，模型还能读到原文吗

## 同一份输出，三个读者

上一章确认最终总价只能交给模型一次。现在假设两个窗口都打开了作业列表，想看报价走到哪一步。如果它们直接反复调用 `job_output`，模型稍后进来就可能什么都读不到。我们需要两条入口。界面带着自己的位置来看，模型按已有的消费位置领取。

在 macOS 或 Linux 的 `go` 目录运行。这个例子在临时工作区启动本机 `/bin/sh`，没有远程模型。它往标准输出写 `价7`，往标准错误写 `Q`，两个观察者各读到 5 字节，随后模型仍能读到两路内容。标准错误只是程序的另一条输出通道，不一定意味着执行失败。

```sh
go test -count=1 -v ./internal/jobs -run '^TestJobObservationDemo$'
```

在 `go` 目录运行

```sh
go run ./cmd/learn 178
go test -v ./_work -run '^Test178'
```

在 `_work/178_watchoffset.go` 补全 `SeenChunks`。先读[用例](../go/learn/178_watchoffset_test.go)，再对照[参考实现](../go/learn/178_watchoffset.go)。

## 从汉字中间继续

练习把真实实验稍微改一下。在两路输出前加一个 `a` 作为开场记录，累计位置如下。区间左边包含，右边不包含。

| 块 | 范围 | 大小 |
| --- | --- | --- |
| `a` | `[0,1)` | 1 字节 |
| `价7` | `[1,5)` | 4 字节 |
| `Q` | `[5,6)` | 1 字节 |

把起点设为 2。按字节切割会丢掉汉字开头。判断一块的结束位置是否大于 2，第二、三块都要完整返回。起点改成 5 则跳过第二块。读者下一次应使用返回的 `next`，不能把拿到的整块长度简单加到 2 上，那样会算成 7。

## 原版 DSH 为什么给块一个起点

先看 [`append`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/ring.ts#L55-L69) 记下累计字节数，再由 [`readAt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L339-L345) 查调用者、验证偏移，最后到 [`readFrom`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/ring.ts#L100-L112) 看整块相交判断。一次查看会复制可读记录，改动本次结果不应该污染其他窗口。

## 进阶实作　从指定字节位置查看整块输出

```sh
go run ./cmd/learn -deep 178
go test -overlay=./_deep178/overlay.json -v ./internal/jobs -run '^TestDeep178'
```

在 `_deep178/ring.go` 重建 [`readFrom`](../go/internal/jobs/ring.go)，用[进阶测试](../go/internal/jobs/deep178_test.go)检查。

在 [Go 的作业表](../go/internal/jobs/observer.go) 跟到 `ReadAt` 和 `Consume`，再对照 [TS 的 ObservationRing](../ts/jobs-observer.ts)。普通模型工具仍走[通知与领取仲裁](../go/internal/jobs/registry.go)。界面应走查看入口。原版和两端课程使用[同一组固定输出](../tests/fixtures/job-view.json)验证位置关系。

[177 明明完成了，为什么第二次读不到总价](177-flowonce.md) ← [全书目录](README.md) → [179 前缀丢了一段，为什么还有两种缺口标记](179-watchtail.md)
