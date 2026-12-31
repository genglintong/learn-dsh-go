# 184 写下单价前先给这份数据定规矩

## 先让七元活过一次重启

上章关掉了作业服务，临时进度随之消失。商品价格却有另一条要求。今天把 A 调成八元，明天打开店铺时还得是八元。先在 `go` 目录运行[这份完整的小程序](../go/internal/storage/example_test.go)。它只在测试专用目录里写入虚构商品，结束后自动清理。

```sh
go test -count=1 -v ./internal/storage -run '^TestBasketDemo$'
```

请找三条输出。先看到 `提交 basket.prices.A = 7`，然后看到同一个位置变成 8，最后一次读取来自新建的服务，显示 `重开 A = 8`。如果最后一行仍由旧服务打印，我们只能证明内存里存着 8。

## 先写一条数据的地址

把这串名字分成三格。`basket` 是域，一组一起打开和关闭的数据。`prices` 是表，规定放进来的每条价格怎样识别。`A` 是记录键，选中一件商品。存储后端决定这三格如何落到磁盘上。整表布局会写 `basket.json`，分文件布局则可能写 `basket/prices/A.json`。

在 `go` 目录运行

```sh
go run ./cmd/learn 184
go test -v ./_work -run '^Test184'
```

在 `_work/184_storename.go` 补全 `DomainNameOK`。先读[用例](../go/learn/184_storename_test.go)，再对照[参考实现](../go/learn/184_storename.go)。

先让空串失败，再检查第一个字节，最后遍历剩余字节。要是先写 `name[0]`，空串会使程序崩溃。放进 `2_items`、`a_b2` 和 `../other`，预测哪些能到达读盘那一步。域名和表名用同一套规则，商品键可以用大写的 A。后面会单独处理键。

## 原版 DSH 在哪一层看名字

[`UNIT_NAME_RE`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage/src/backend.ts#L9-L10) 定义名称的字符范围。[`defineDomain`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/spec.ts#L107-L121) 还会检查存储版本和全局槽。全局槽是一份全域共用的值，例如店铺税率。文件里的 `null` 表示从未写过，所以原版拒绝把它声明成合法的全局值。[`descriptorOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/spec.ts#L154-L163) 把业务声明缩成后端所需的字段，业务类型的判定留在域这一层。

## 进阶实作　在打开之前验证存储声明

```sh
go run ./cmd/learn -deep 184
go test -overlay=./_deep184/overlay.json -v ./internal/storage -run '^TestDeep184'
```

在 `_deep184/storage.go` 重建 [`validate`](../go/internal/storage/storage.go)，用[进阶测试](../go/internal/storage/deep184_test.go)检查。

对照 [Go 的 Spec](../go/internal/storage/storage.go) 和 [TS 的 defineDomain](../ts/storage-model.ts)。Go 的 `Validator` 返回布尔值，原版使用可以解析并转换数据的 schema。课程的小店只接受整型价格，实际文件的解析与修复放到第 189 章。

[183 关掉服务之后，旧任务为什么还在列表里](183-watchremove.md) ← [全书目录](README.md) → [185 同时打开两次，第二个句柄从哪来](185-storeowner.md)
