# 205 一笔请求里为什么有两种名字

## 模型配置里填的究竟是什么

从第 204 章的缓存回到一次模型请求。假设采购助手需要问模型一件商品的价格。开发、演示和部署环境用不同的授权。怎样让它们共用同一份配置，又避免把本机的值写进教学材料？

打开[只含名称的补丁](../examples/model-reference.patch.yml)。`apiKeyEnv` 后面填的是环境变量名。部署者在启动进程时提供变量，SDK 到宿主环境查这个名字。再看授权服务里的 `shop/price`，这个键代表一条由提供方负责的记录。单独保存一个引用名，或构造出合法的记录键，都还没有完成授权。

先运行[离线小程序](../go/internal/credentials/example_test.go)，不需要准备账号，也不会发请求。

```sh
go test -v -count=1 ./internal/credentials -run '^TestRoutingDemo$'
```

三行分别是已配置时选择 `api-key`、未配置时选 `account`、值异常时停止。这里故意让调用方同时接受两种授权，并提供模拟账号。第 209 章会解释为什么实际的密钥专用路线没有第二个候选。

在 `go` 目录运行

```sh
go run ./cmd/learn 205
go test -v ./_work -run '^Test205'
```

在 `_work/205_slotname.go` 补全 `PairName`。先读[用例](../go/learn/205_slotname_test.go)，再对照[参考实现](../go/learn/205_slotname.go)。

## 试着把两种名字混用

把 `SHOP_PRICE` 交给记录解析器。它缺少斜线。再试 `shop/price/v2`。如果只找第一道斜线就返回，右侧会带进第二道斜线。正确做法是先拆分，再检查左右两段各自的规则。用 `shop/order-2` 验证数字可以出现在后续位置。

## 原版 DSH 的两个入口

[`REF_PATTERN`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials/src/index.ts#L21-L24) 限制引用名，允许下划线。记录键的每段都用小写字母开头。[`credentialKey`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials/src/index.ts#L71-L78) 负责构造，[`parseCredentialKey`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials/src/index.ts#L87-L94) 拆开外部输入后也复用这套检查。

## 进阶实作　把两个字段封成记录键

```sh
go run ./cmd/learn -deep 205
go test -overlay=./_deep205/overlay.json -v ./internal/credentials -run '^TestDeep205'
```

在 `_deep205/credentials.go` 重建 [`ParseKey`](../go/internal/credentials/credentials.go)，用[进阶测试](../go/internal/credentials/deep205_test.go)检查。

对照 [TS 的 parseCredentialKey](../ts/credentials.ts) 和 [Go 的 ParseKey](../go/internal/credentials/credentials.go)。Go 用具名字符串 `Key` 提醒调用者这是记录键。显式类型转换能绕过构造函数，因此真正写入记录时仍要检查一次。

[204 一连来了十条消息，何时才写盘](204-cacheclock.md) ← [全书目录](README.md) → [206 查到一个值就可以发给模型吗](206-wirevalue.md)
