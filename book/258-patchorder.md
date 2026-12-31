# 258 新价格为何抹掉旧标签

上章把两个请求头放在一起看，发现模型会替调用方填入缺省值。现在把时间往前拨。用户从菜单选中一个模型，关掉程序又打开，宿主从哪里拿到这次选择？先不要写保存函数。取一份配置，预测读回来的内容。读错了，后面即使原样写回也会丢数据。

在 `go` 目录运行

```sh
go run ./cmd/learn 258
go test -v ./_work -run '^Test258'
```

在 `_work/258_patchorder.go` 补全 `ApplySettings`。先读[用例](../go/learn/258_patchorder_test.go)，再对照[参考实现](../go/learn/258_patchorder.go)。

## 先用价格看懂覆盖单位

底层给茶标价 12，另有一个文字标签。现在只想把价格换成 15。试着把这两行写在纸上，再分别用三种补丁覆盖。

| 本层提供的配置 | 应用后价格 | 应用后标签 |
| --- | --- | --- |
| 没有 `config` 字段 | 12 | 茶 |
| `config: {}` | 缺省 | 缺省 |
| `config: {price: 15}` | 15 | 缺省 |

Go 的 `len` 在空映射和 `nil` 上都返回零。先写一个按长度跳过的版本，观察第二行为什么失败。改为判断映射是否为 `nil`。把输入层的映射复制一份作为新的当前配置。试试只给结果改价格，原始层应该仍能用于下一次计算。

这解释了一个日后会遇到的现象。旧配置有 `model` 和 `reasoningEffort`，新配置只提供 `model`。如果逐键更新旧映射，模型会背上上次的手工强度。

## 进阶实作　实现有顺序的插件配置合成

```sh
go run ./cmd/learn -deep 258
go test -overlay=./_deep258/overlay.json -v ./internal/profile -run '^TestDeep258'
```

在 `_deep258/compose.go` 重建 [`Compose`](../go/internal/profile/compose.go)，用[进阶测试](../go/internal/profile/deep258_test.go)检查。

## 回到插件条目

插件这层还有身份字段。用 [十组共享输入](../tests/fixtures/profile-rows.json) 中的 `replace` 对照。第一层 `insert` 引入 `a`，其配置有两个键。下一层给同一标识的 `config` 只放 `b`。插件名称仍保留，配置内只剩第二层给的那个键。再看 `nested`，发现组内新插入的子项也要能被下一条补丁找到。更新条目树后再建索引，才能把后面的修改送到正确位置。

```sh
go test -v ./internal/profile -run '^TestProfileCompose$'
```

## 原版 DSH 在哪里规定顺序

从 [`readProfilePatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-context.ts#L75-L85) 找出部署包、当前配置目录、用户目录、命令行覆盖的先后。原版还可能在末尾追加遥测策略。跟到 [`composeEntries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L857-L864)，它复制并展平输入，再委托 [`applyEntryPatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L858-L864) 更新条目。对象替换结论也有原版组件运行结果支撑，单看这个委托调用看不出全部细节。

[TypeScript 的独立合成器](../ts/profile-document.ts) 和 Go 使用同一组输入。课程的配置编辑器接受显式传入的层，此处没有启动第三方插件，也不会读取你自己的用户配置。

[257 重启后该记住上次的强度吗](257-defaultmarker.md) ← [全书目录](README.md) → [259 同一个名字出现三次能改哪一个](259-editaddress.md)
