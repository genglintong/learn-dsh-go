# 185 同时打开两次，第二个句柄从哪来

## 两个调用都看到了空位

把打开价格表的过程画成四步。先查有没有打开过，再读文件，创建内存表，最后放进已打开列表。如果甲在读文件时乙也来查，列表仍然是空的。两份内存表各从七元起步，分别涨价一元，再相继写回八元。顾客少付了一元。

在 `go` 目录运行

```sh
go run ./cmd/learn 185
go test -v ./_work -run '^Test185'
```

在 `_work/185_storeowner.go` 补全 `ClaimDomain`。先读[用例](../go/learn/185_storeowner_test.go)，再对照[参考实现](../go/learn/185_storeowner.go)。

## 把占名提前一个等待点

练习用一个回调模拟磁盘。先写 `reserved[name] = true`，然后调用 `load`。在它里面再申请一次相同名字。第二次必须马上返回，加载次数仍为一。这里故意让两个操作在同一个线程里相遇，读者无需靠调整睡眠时间碰运气。

| 时刻 | 已占用 | 可以取到句柄 |
| --- | --- | --- |
| 第一次申请前 | 否 | 否 |
| 正在读文件 | 是 | 否 |
| 读完并通过校验 | 是 | 是 |
| 打开失败并清理后 | 否 | 否 |

再把第一次读取改成失败。如果写成“凡是失败都释放”，重复申请的人也会把甲的占用删掉。申请者只有亲自占到了空位，才拥有归还资格。

## 原版 DSH 先占域名，再找实际存储

从 [`open`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/index.ts#L103-L119) 看见第一处等待点之前的占名。接着它查路由，例如指定 `basket` 由另一个后端处理。[`register`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage/src/registry.ts#L25-L37) 让后端得到自己的卸载函数，卸载时还要核对身份。跳到 [`reserved`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/index.ts#L154-L173) 看两层异常处理。业务校验失败要关掉已经打开的存储单元，打开阶段的任何失败都要归还名称。

## 进阶实作　拒绝重复打开并在错误后归还名字

```sh
go run ./cmd/learn -deep 185
go test -overlay=./_deep185/overlay.json -v ./internal/storage -run '^TestDeep185'
```

在 `_deep185/facility.go` 重建 [`Open`](../go/internal/storage/facility.go)，用[进阶测试](../go/internal/storage/deep185_test.go)检查。

[Go 的 Facility](../go/internal/storage/facility.go) 在互斥锁内用空指针表示占位，释放锁之后才读盘。[TS 的 DomainFacility](../ts/storage.ts) 将正在打开的操作和已完成的句柄分开存放。先用一个残缺文件触发失败，再写回[旧档样本](../tests/fixtures/basket.json)，同一服务应该能重新打开。这里的唯一性只覆盖这个服务实例。两个完全独立的进程同时写同一目录仍需要额外协调。

[184 写下单价前先给这份数据定规矩](184-storename.md) ← [全书目录](README.md) → [186 回调读到七元还是八元](186-storecommit.md)
