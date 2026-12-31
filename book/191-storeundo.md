# 191 删到第二个文件失败，怎样还原第一个

## 第二次改名才出错

上章把删除请求化成了 A 和 B 两个真实存在的键。假设先直接移除 `A.json`，再移除 `B.json`。第二步因权限问题失败。你可以不通知听众，却已经无法在重启时从文件里找回 A 的旧价格。把顺序倒过来只会交换受影响的商品。

在 `go` 目录运行

```sh
go run ./cmd/learn 191
go test -v ./_work -run '^Test191'
```

在 `_work/191_storeundo.go` 补全 `StageDelete`。先读[用例](../go/learn/191_storeundo_test.go)，再对照[参考实现](../go/learn/191_storeundo.go)。

## 先给每个被移动的文件留一条回去的路

给 A 加后缀 `.deleting`。读取表时只看以 `.json` 结尾的文件，A 会暂时离开正常读取路径，原来的内容仍可找回。接下来移动 B。进阶练习预先创建了一个名为 `B.json.deleting` 的目录，这样第二次移动必定遇到障碍，测试不受当前用户是否能修改权限的影响。

| 位置 | A | B | 能否发布成功 |
| --- | --- | --- | --- |
| 第一次移动后 | 暂存名 | 原名 | 不能 |
| 第二次失败，恢复成功 | 原名 | 原名 | 不能，仍可重试 |
| 第二次失败，恢复也失败 | 需要重查 | 原名 | 不能，停止读写 |

所有移动完成并且目录同步成功，才允许删除暂存文件。回滚过程中即使一项没有还原，也要尝试还原其余项。把基础练习中的输入换成 A、B、C，让第三项移动失败、第二项还原失败，观察第一项是否仍然会被尝试。

## 原版 DSH 怎样退出错误分支

[`deleteRecords`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/per-record-unit.ts#L240-L247) 先把整批键检查一遍。[`removeDocuments`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/per-record-unit.ts#L254-L269) 为已经移动成功的记录保存原名和暂存名。[`restoreFailures`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/per-record-unit.ts#L269-L295) 记录恢复中的错误。后端无法确认状态时返回 `unknown-state`。这套步骤能处理调用返回错误的情况。进程在两个改名之间强制退出，仍然没有跨文件的事务日志。

## 进阶实作　暂存批量删除并处理回滚失败

```sh
go run ./cmd/learn -deep 191
go test -overlay=./_deep191/overlay.json -v ./internal/storage -run '^TestDeep191'
```

在 `_deep191/publish.go` 重建 [`remove`](../go/internal/storage/publish.go)，用[进阶测试](../go/internal/storage/deep191_test.go)检查。

[Go 的 remove](../go/internal/storage/publish.go) 按暂存顺序倒着还原，[TS 的 removeRecords](../ts/storage-json.ts) 同样处理。原版按登记顺序还原。用 `go test -count=1 ./internal/storage -run '^Test(Rollback|Deep191Rollback)$'` 验证文件、内存和通知三处。

[190 删除四个键，为什么只发两条通知](190-storebatch.md) ← [全书目录](README.md) → [192 还有两笔改价，关闭要等到什么时候](192-storeclose.md)
