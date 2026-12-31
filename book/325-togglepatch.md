# 325 把开关拨回去为什么少了一行

价格查询默认开启。你把它关掉，配置多了一行 `disabled: true`。又把它打开，文件要变成 `disabled: false` 吗？想象下次更新时包默认关闭这个功能。显式写了假值的人仍然强制开启，删除覆盖的人却会跟随新默认值。

在 `go` 目录运行

```sh
go run ./cmd/learn 325
go test -v ./_work -run '^Test325'
```

在 `_work/325_togglepatch.go` 补全 `SwitchAction`。先读[用例](../go/learn/325_togglepatch_test.go)，再对照[参考实现](../go/learn/325_togglepatch.go)。

## 在副本里拿走这一行

先把三个值写在纸上。底层继承的是开，当前覆盖后是关，希望变成开。临时忽略最后一条覆盖，发现结果已经满足目标。若这一行只有编号和开关，可以去掉整行。

现在增加一个独立参数。

```yaml
- id: price
  disabled: true
  config: { amount: 3 }
```

再次希望开启。整行删除会连金额参数一起丢掉，这次只改 `disabled`。如果没有现成的覆盖并且继承值与目标不同，才需要在末尾新增一行。注意业务层输入是 `enabled`，落到文件里要取反。

## 进阶实作　保留手写配置并消除冗余开关

```sh
go run ./cmd/learn -deep 325
go test -overlay=./_deep325/overlay.json -v ./internal/profile -run '^TestDeep325'
```

在 `_deep325/switch.go` 重建 [`SwitchPatch`](../go/internal/profile/switch.go)，用[进阶测试](../go/internal/profile/deep325_test.go)检查。

## 原版 DSH 怎样保住手写内容

[`writePluginEnabled`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/patch.ts#L25-L36) 先读成 YAML 文档，保留注释和节点信息。[`target`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/patch.ts#L43-L47) 从后往前找最后一个匹配项，跳过插入和明确指向其他模块的行。只找最后一项，才能处理早期覆盖还在、后来又加了一条的情形。

[`implied`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/patch.ts#L49-L52) 实际重新合成一次去掉目标行后的配置。[`onlySwitch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/patch.ts#L56-L76) 还会排除锚点和复杂节点，删除时安置原有注释。进阶题让你先处理带注释的纯开关，再处理上面那行混合配置，最后重复相同请求，断言没有重写且内容逐字节相同。

对照 [TS 的 switchPlugin](../ts/profile-document.ts)，看它何时返回未变更。Go 使用 YAML 节点编辑，两个库重新序列化时的缩进可以不同。比较解析后的字段、注释是否仍在，以及没有变化时保留下来的原文。

[324 看到实例编号就能关掉它吗](324-patchaddress.md) ← [全书目录](README.md) → [326 写了支持 Linux 就一定能加载吗](326-hostplatform.md)
