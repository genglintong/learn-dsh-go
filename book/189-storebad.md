# 189 一个坏文件会拖住所有会话吗

## 先把损坏分成两层

给每件商品分配独立文件后，某一行写坏了会怎样？把 A 的价格写成整数 7，B 的价格写成布尔值，C 的文件版本写成尚未支持的版本，D 则只留下一个左花括号。若把四个文件都直接解成整数，读者很难判断哪些值得备份。

在 `go` 目录运行

```sh
go run ./cmd/learn 189
go test -v ./_work -run '^Test189'
```

在 `_work/189_storebad.go` 补全 `RecordFate`。先读[用例](../go/learn/189_storebad_test.go)，再对照[参考实现](../go/learn/189_storebad.go)。

## 顺着文件在两层之间移动

| 输入 | 后端能交出业务值吗 | 业务层接下来做什么 |
| --- | --- | --- |
| A 的外层合法且价格为 7 | 能 | 保留 7 |
| B 的外层合法但值为 `false` | 能 | 严格模式停止打开，允许隔离时先移走原文件 |
| C 的版本无法识别 | 不能 | 不参加业务校验，保留原文件 |
| D 缺少后半截 | 不能 | 同样跳过这次读取 |

在 `go` 目录运行。`TestRepair` 还加入了一个带点的文件名。`TestRepeatBackups` 连续两次写入同名坏行，检查两份备份都还存在。

```sh
go test -count=1 ./internal/storage -run '^Test(Repair|RepeatBackups|LocalCacheGuard)$'
```

## 原版 DSH 什么时候留下备份

从 [`parseRecord`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/format.ts#L117-L128) 进去，观察哪些分支直接返回缺失。随后看 [`backupRecord`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/index.ts#L120-L142) 在业务校验失败后才有机会执行。只有后端支持单行移动并且域声明了 `backup-and-skip` 才能恢复其他行。全局槽出错或整表布局缺少单行备份能力时仍会失败。

## 进阶实作　对已经识别的记录执行校验和备份

```sh
go run ./cmd/learn -deep 189
go test -overlay=./_deep189/overlay.json -v ./internal/storage -run '^TestDeep189'
```

在 `_deep189/facility.go` 重建 [`validateLoaded`](../go/internal/storage/facility.go)，用[进阶测试](../go/internal/storage/deep189_test.go)检查。

[Go 的校验](../go/internal/storage/facility.go) 和 [TS 的打开过程](../ts/storage.ts) 都在句柄交到调用方前完成这些动作。原版 [`backupStamp`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/per-record-unit.ts#L369-L372) 只精确到分钟。课程在同名备份出现时再追加序号，避免连续修复覆盖上一次证据。

隔离只是换名字。文件里还保留原值。请在测试临时目录里做实验。导出检查还会拦住 `.json.bak.` 后面带时间戳的文件。

[188 最后一行删空，旧记录为什么又回来了](188-storeseed.md) ← [全书目录](README.md) → [190 删除四个键，为什么只发两条通知](190-storebatch.md)
