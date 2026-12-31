# 130 翻到下一页之前究竟发生了什么

## 第一页没有重复，为什么第二页漏了一条

沿用上一章的顺序 `[0,5,3,2,4]`，每次取两条。第一页拿走 0 和 5。如果下一次请求之前，有人把更相关的报价写进开头，继续从下标 2 读就会再次看到 5。偏移量只对原先的结果集有意义。

在 `go` 目录运行

```sh
go run ./cmd/learn 130
go test -v ./_work -run '^Test130'
```

在 `_work/130_pagebound.go` 补全 `ContinuePage`。先读[用例](../go/learn/130_pagebound_test.go)，再对照[参考实现](../go/learn/130_pagebound.go)。

## 不用手抄游标做这个实验

从仓库根运行。测试在同一进程里拿到第一页，用下一页凭据完成后续动作。每次都重新执行 `go run` 会启动不同的实例，旧凭据立刻无效。

```sh
npm run build
node --test --test-name-pattern='session query Go binds pagination' tests/contract.mjs
```

读[测试脚本](../tests/session-query.mjs)的 `binds pagination` 一段。先找到 `within` 和 `global`。前者只查 alpha，后者在所有会话里找。依次预测下面的结果，再打开断言。

| 改哪里 | alpha 自己的下一页 | 全部会话的下一页 |
| --- | --- | --- |
| 查询里的重复空白 | 折叠后相同，可继续 | 折叠后相同，可继续 |
| 另一个会话的内容 | 可继续 | 数据过期 |
| alpha 的正文 | 数据过期 | 数据过期 |
| 用原凭据换一个短语或页大小 | 请求无效 | 请求无效 |

原理分三步。先把词、范围和筛选条件规范化，接着确定哪组数据会影响这次查询，最后取已经交付的条数。读数据库时可以多取一条探路，但不能把多读的那条算进偏移。

## 原版 DSH 怎样区分两类错误

[`requestFingerprint`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/query.ts#L244-L262) 生成请求身份，[`page`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L962-L975) 决定是否还有下页。[`decodeCursor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L980-L1011) 先检查实例、范围、请求和偏移是否合法，再判断版本。单会话所用的版本见 [`_targetObservation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L711-L731)。`INVALID_CURSOR` 提示请求参数或实例不一致，`STALE_CURSOR` 表明请求仍然匹配，但结果集变过，应从第一页重新取得一致顺序。

比较 [Go 的 pageOffset](../go/internal/sessionquery/page.go) 和 [TS 的 pageOffset](../ts/query-index.ts)。原版把包含请求信息的 JSON 进行 Base64URL 编码。课程只把版本、偏移和校验值交出去，校验值由当前进程用 HMAC 绑定请求，避免把可读的搜索词和会话名带出去。两边都不把下一页凭据跨实例复用，编码格式各自独立。

## 进阶实作　先确认请求再判断观察是否过期

```sh
go run ./cmd/learn -deep 130
go test -overlay=./_deep130/overlay.json -v ./internal/sessionquery -run '^TestDeep130'
```

在 `_deep130/page.go` 重建 [`pageOffset`](../go/internal/sessionquery/page.go)，用[进阶测试](../go/internal/sessionquery/deep130_test.go)检查。

先用另一个请求读旧页，再同时改数据版本。应当优先报告请求无效。换回正确请求，只改变版本，才是过期。最后按这条顺序从头复做整组实验，依次列出来源、恢复前缀、找出替换、提取文本、选择候选、取下一页。每一步都能指出下一步拿走了哪些状态。

[129 同一会话命中了五条该展示哪条](129-bestmatch.md) ← [全书目录](README.md) → [131 同样是命令，为什么第二次看不到变量](131-shellscope.md)
