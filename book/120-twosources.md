# 120 在线状态和磁盘记录算几份会话

## 为什么关掉终端后第一次查到的结果变了

第 119 章解决了分支该继承谁的身份。现在换到另一个程序。它想显示一行「报价会话」，让用户点开继续读。磁盘上已经有五条事件，第六条先出现在内存里。分别枚举两边会出现两个同名条目，只读磁盘又会漏掉最后一次改价。

先用一个独立程序观察。`go` 目录下运行，输入每行一个请求。`--demo` 只在内存中构造虚构会话，不需要模型、凭据或已有文件。

```sh
go run ./cmd/query --demo <<'END'
{"method":"listSessions"}
{"method":"readTitleSnapshots","params":{"sessionIds":["alpha","absent","alpha"]}}
{"method":"listEvents","params":{"sessionId":"alpha"}}
END
```

只有一行 `alpha`，`live` 为真，`persisted` 为假。第二个请求只有两项，缺席者那一项失败，同一会话没有重复查两次。第三个请求返回六条事件的目录。后面十章都用这些编号。

在 `go` 目录运行

```sh
go run ./cmd/learn 120
go test -v ./_work -run '^Test120'
```

在 `_work/120_twosources.go` 补全 `PreferObservation`。先读[用例](../go/learn/120_twosources_test.go)，再对照[参考实现](../go/learn/120_twosources.go)。

## 先写出会出错的合并

1. 把磁盘记录和在线记录都放进 `map[string]Observation`，后写入的覆盖先写入的。试着把在线记录的创建时刻从 10 改为 11。为什么得到的仍是一个看起来合法的条目？
2. 在覆盖前比较不可变字段。两份创建时间不同，说明这个标识下面有两个互相矛盾的来源，目录返回 `SOURCE_CONFLICT`。在线比磁盘多一条事件完全正常，不能拿事件条数判定身份。
3. 身份一致时保留两个标记，正文从在线快照读。释放在线来源，下一次查询自然回到磁盘。标题为空时也要保留成功项，否则读者无法分辨「还没命名」和「会话不存在」。

## 原版 DSH 为什么有两条读取路径

原版 [`listSessions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/corpus.ts#L62-L86) 先登记持久来源，由 [`assertSessionHeadersCompatible`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/sources.ts#L11-L25) 检查覆盖前提。再看 [`load`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/corpus.ts#L98-L109) 的第一个返回位置。已知要打开的会话恰好在线，可以直接复制，连可选持久层都不用访问。因此同一组冲突数据会让列表失败，却仍允许你读到正在打字的那一份。[`projectMany`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/corpus.ts#L139-L156) 将这个决定推广到批量标题。

在 [Go 读取器](../go/internal/sessionquery/read.go) 找 `target` 和 `batch` 两条捷径，对照 [TS 的 Corpus.observe](../ts/query-source.ts)。练习里用可比较的结构体来说明身份。真实 V4 头有可选字段，不能把两个 Go 映射直接用 `==` 判断，也不能让一个暂时缺席的层数字段打断重开。

## 进阶实作　检验不可变的来源身份

```sh
go run ./cmd/learn -deep 120
go test -overlay=./_deep120/overlay.json -v ./internal/sessionquery -run '^TestDeep120'
```

在 `_deep120/read.go` 重建 [`compatible`](../go/internal/sessionquery/read.go)，用[进阶测试](../go/internal/sessionquery/deep120_test.go)检查。

依次删掉深度、设为 0、设为 1。前两次应当等价，第三次必须报告冲突。再从仓库根运行 `node --test --test-name-pattern='session query Go detects conflicting' tests/contract.mjs`，先用 `npm run build` 生成进程。这个实验同时检查单条、批量、目录和全文检索四个入口。

[119 一份分支日志为何有两份身份](119-forkowner.md) ← [全书目录](README.md) → [121 进程退出后查询能补写日志吗](121-readtail.md)
