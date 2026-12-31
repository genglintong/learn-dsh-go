# 188 最后一行删空，旧记录为什么又回来了

## 从一张表拆成每件商品一个文件

整表有个明显代价。只改一件商品也要重写全部商品。会话列表同样如此，每一次对话都改动一行缓存，若列表有几千行，代价会逐渐增大。把每行单独保存，可以让更新集中在一个文件里。新的问题是怎样接手已经存在的旧表。

在 `go` 目录运行

```sh
go run ./cmd/learn 188
go test -v ./_work -run '^Test188'
```

在 `_work/188_storeseed.go` 补全 `SeedFromLegacy`。先读[用例](../go/learn/188_storeseed_test.go)，再对照[参考实现](../go/learn/188_storeseed.go)。

## 重现一次被撤销的删除

先画出下面的目录。只有左边的旧文件存在时，程序可以从它引导出右边的文件。右边每份文件都有自己的版本号。

```text
basket.json                  basket/
                               prices/
                                 A.json    version 2, record 7
                                 B.json    version 2, record 8
```

打开一次，删掉 A 和 B，退出，再打开。此时价格为零条，`prices` 目录仍然存在。若循环结束后根据 `len(records) == 0` 选择旧文件，两个商品都会回来。程序犯的错是把“从未使用新格式”和“新格式里没有商品”记成同一种状态。

回到练习，先判断已经存在的表目录和全局文件，再考虑是否能接受旧文件。把现有目录换成一张从未声明过的表，它不能替当前表决定是否已经迁移。

## 原版 DSH 如何判定迁移时机

[`loadPerRecordState`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/per-record-unit.ts#L70-L86) 为已声明的表准备空视图，[`hasNewState`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/per-record-unit.ts#L85-L103) 在检查目录项时记录分文件是否接手。[`bootstrapLegacyUnit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/per-record-unit.ts#L125-L158) 只导入能识别的旧表数据，旧文件本身仍留在磁盘上。商品样本的全局槽原为 3，迁移后读到的是初始值 1。需要沿用旧税率的应用，要自己设计业务迁移步骤。

## 进阶实作　识别分文件是否已接管

```sh
go run ./cmd/learn -deep 188
go test -overlay=./_deep188/overlay.json -v ./internal/storage -run '^TestDeep188'
```

在 `_deep188/records.go` 重建 [`loadRecords`](../go/internal/storage/records.go)，用[进阶测试](../go/internal/storage/deep188_test.go)检查。

对照 [Go 的 loadRecords](../go/internal/storage/records.go) 与 [TS 的 loadRecords](../ts/storage-json.ts)。在 `go` 目录执行 `go test -count=1 ./internal/storage -run '^Test(Split|Deep188Directory)$'`。前者还写入一个全局文件，后者只留下空目录。课程端在迁移前会先检查所有记录键。逐项写文件仍有中途断电的窗口，不保证整次迁移一起成功。

[187 文件里有版本一，程序已经到版本四](187-storestamp.md) ← [全书目录](README.md) → [189 一个坏文件会拖住所有会话吗](189-storebad.md)
