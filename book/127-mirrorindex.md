# 127 在线文档为什么不能留在磁盘索引

## 为什么关掉查询器，旧词又能搜到了

持久档里写的是 blue，在线会话里写的是 green。只想让界面搜到最新一份内容，很容易写出「先把旧索引删掉，再把在线文档写进去」。这会把尚未保存的内容写到磁盘，退出后还可能错误地盖住原档。

在 `go` 目录运行

```sh
go run ./cmd/learn 127
go test -v ./_work -run '^Test127'
```

在 `_work/127_mirrorindex.go` 补全 `IndexLocation`。先读[用例](../go/learn/127_mirrorindex_test.go)，再对照[参考实现](../go/learn/127_mirrorindex.go)。

## 把两张表画在纸上

先把 `stored` 固定为真。当前连接有一张临时表，文件里有一张持久表。表里出现一行，不代表它一定能出现在这次搜索里。

| 操作 | 持久表 | 临时表 | 本次可搜索 |
| --- | --- | --- | --- |
| 读到磁盘原档 | blue | 空 | blue |
| 同名在线内容出现 | blue | green | green |
| 在线来源释放 | blue | 空 | blue |
| 原档被作者改写 | yellow | 空 | yellow |
| 原档也被移除 | 空 | 空 | 无 |

第一步设计写入计划，先处理不存在的来源。第二步刷新临时内容，查询时让在线来源遮住同名持久文档。第三步把删除、替换和新增放到同一事务。假如删完 blue 后解析 yellow 失败，回滚必须同时保住旧表和翻页版本。只有提交成功才发布新版本。

## 原版 DSH 的两个寿命

[`ensurePersistentSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/schema.ts#L103-L124) 创建持久结构，[`ensureTemporarySchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/schema.ts#L141-L166) 再为当前连接建临时结构。跟着 [`_reconcile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L408-L439) 看它怎样对照上次修订，最后去 [`_replaceLiveSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L617-L643) 找出在线正文实际插入的表。

[Go 的 Index.reconcile](../go/internal/sessionquery/index.go) 用 `database/sql` 和内嵌 SQLite。固定一个连接是因为临时表属于连接，放回连接池再换一条连接就看不到同一张表。[TS 的 Search.refresh](../ts/query-index.ts) 使用 Node 自带的 SQLite。原版能增量更新在线记录，本课每次在事务中重填临时表。课程索引有单独的格式标记，只在课程两端互开。

## 进阶实作　在一次事务里同步两张索引表

```sh
go run ./cmd/learn -deep 127
go test -overlay=./_deep127/overlay.json -v ./internal/sessionquery -run '^TestDeep127'
```

在 `_deep127/index.go` 重建 [`reconcile`](../go/internal/sessionquery/index.go)，用[进阶测试](../go/internal/sessionquery/deep127_test.go)检查。

先运行 `go test ./internal/sessionquery -run '^TestDeep127'`。测试中间故意让一个来源变坏，检查版本是否保持不变。再从仓库根执行 `node --test --test-name-pattern='session query (Go|TypeScript) to ' tests/contract.mjs`，看两端轮流重开同一份派生索引。练习用临时目录，别拿自己的聊天记录或别的 SQLite 文件尝试。

正常查询默认 `:memory:`。确有需要时才指定 `--index` 指向自己私有目录中的新文件，持久文本可能包括提问、工具参数、错误消息和已经被摘要遮住的内容。不要提交数据库和同目录的日志文件。

[126 为什么七个范围会超出查询上限](126-querycost.md) ← [全书目录](README.md) → [128 怎样留下命中词和两侧的上下文](128-hitwindow.md)
