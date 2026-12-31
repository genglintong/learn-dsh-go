# 299 同名换版后子代理继承哪一套

刚刚下架的 `store` 又回来了。旧版的工具是查库存 `stock`，新版只有查价 `price`。父代理还在按旧版拆任务，准备把一部分盘点工作交给子代理。只把字符串 `store` 传下去会发生什么？

在 `go` 目录运行

```sh
go run ./cmd/learn 299
go test -v ./_work -run '^Test299'
```

在 `_work/299_presetchild.go` 补全 `InheritPreset`。先读[用例](../go/learn/299_presetchild_test.go)，再对照[参考实现](../go/learn/299_presetchild.go)。

## 用两份同名定义制造差异

打开[公共夹具](../tests/fixtures/presets.json)，先看 `base` 和 `renew`。两者有相同的外层编号。接下来把“新建一个独立会话”和“从一个父代理派生子代理”分开运行。

1. 注册第一版并让父代理取得一份引用。下架后父代理持有的版本仍然存在。
2. 再注册第二版。新建的独立会话按编号查找，得到 `price`。
3. 让旧父代理启动子代理。它已经有指向第一版的绑定，沿这个指针增持引用，得到 `stock`。
4. 先关闭父代理。若子代理只是借了父指针却没有取得自己的引用，最后这次查库存就可能使用已释放的服务。

把第三步换成按编号重新查询，进阶测试会在工具名单上暴露差异。再尝试从已关闭的父绑定派生。Go 返回找不到，不应偷偷让子代理继承第二版。

## 进阶实作　从父绑定直接保留旧版本

```sh
go run ./cmd/learn -deep 299
go test -overlay=./_deep299/overlay.json -v ./internal/preset -run '^TestDeep299'
```

在 `_deep299/binding.go` 重建 [`ComposeFrom`](../go/internal/preset/binding.go)，用[进阶测试](../go/internal/preset/deep299_test.go)检查。

## 什么才是继承的依据

原版 DSH 的 [`generationFor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L180-L184) 顺着当前作用域的父键找到具体版本。[`composeFrom`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L324-L338) 会区分父级压根没有预设与预设存在却无法取回版本，接着用 [`join`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L292-L300) 把子级接到同一作用域下。

[TypeScript 的 composeFrom](../ts/preset.ts)和 Go 都复制对版本的持有关系。对照脚本 `Renew` 还交换了第二、第三步的顺序，让子级先加入再重新注册。两种次序下，父子都继续使用旧版。这个保证只在同一进程的活跃绑定里成立，重启后留在会话头里的仍是编号。

[298 删除菜单项后谁还在用旧工具](298-presetretire.md) ← [全书目录](README.md) → [300 从会话头读出的预设为什么过期了](300-presetevent.md)
