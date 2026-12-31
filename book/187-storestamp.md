# 187 文件里有版本一，程序已经到版本四

## 打开旧文件会立刻改掉它吗

翻开[商品样本](../tests/fixtures/basket.json)。头部写着 `basket`、版本 1，全局槽为 3。`prices` 里有两种商品，还保留一张旧表 `previous`。新程序只声明价格表，也允许读取第一版。如果一打开就把文件写回去，用户只是想看一眼，也会丢掉旧表。

在 `go` 目录运行

```sh
go run ./cmd/learn 187
go test -v ./_work -run '^Test187'
```

在 `_work/187_storestamp.go` 补全 `AcceptStamp`。先读[用例](../go/learn/187_storestamp_test.go)，再对照[参考实现](../go/learn/187_storestamp.go)。

## 先验证兼容关系，再决定什么时候升级

基础练习用一组故意不连续的版本。当前版本 4，允许直接读取 1 和 3。把存档从 1 改成 2，原来的“小于等于当前版”会放它进来。它可能曾经把价格单位从元改成分。只有自己核实过的版本才能进入声明列表。

进阶测试用真正的整表文件，从 1 升到 2。把下面四步连起来看。

1. 去掉兼容声明，打开会报 `version-mismatch`。
2. 明确允许第一版。读 A 得到 7，此时文件中仍有 `previous`。
3. 把 B 改成 9。落盘的是第二版、全局槽 3 和两行价格。没有声明的旧表不会继续写出。
4. 再把头部名字改成别的域，打开得到 `malformed-medium`。这种错误不能靠增加版本号修复。

## 原版 DSH 的替换发生在哪一步

[`parse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/format.ts#L47-L71) 先看头再识别已知的表。[`openSingleUnit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/single-unit.ts#L29-L52) 在内存里把下次使用的版本设为当前版本。[`writeAtomic`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/atomic.ts#L24-L39) 真正发布时，在目标旁边写一份权限为 `0600` 的新文件。同步文件内容，关闭，改名，最后同步目录。改名使新读者看到完整的一份文件，目录同步用于让名字的更改也有机会持久保存。

## 进阶实作　带着名称和版本读回一份整表

```sh
go run ./cmd/learn -deep 187
go test -overlay=./_deep187/overlay.json -v ./internal/storage -run '^TestDeep187'
```

在 `_deep187/json.go` 重建 [`loadSingle`](../go/internal/storage/json.go)，用[进阶测试](../go/internal/storage/deep187_test.go)检查。

看 [Go 整表读写](../go/internal/storage/json.go)、[提交顺序](../go/internal/storage/publish.go) 和 [TS 文件后端](../ts/storage-json.ts)。课程端在改名成功、最后同步报错时会把状态标成未知。原版单文件层会尝试恢复旧的内存值。两端都不提供多进程同时修改一份整表的事务。

[186 回调读到七元还是八元](186-storecommit.md) ← [全书目录](README.md) → [188 最后一行删空，旧记录为什么又回来了](188-storeseed.md)
