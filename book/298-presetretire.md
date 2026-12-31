# 298 删除菜单项后谁还在用旧工具

一个新需求是把货架预设从菜单移走。两位读者的旧会话都还在盘点。直接释放插件会让这两个会话拿着失效的服务继续运行，只删掉菜单又会让资源一直留在内存中。

在 `go` 目录运行

```sh
go run ./cmd/learn 298
go test -v ./_work -run '^Test298'
```

在 `_work/298_presetretire.go` 补全 `CollectPreset`。先读[用例](../go/learn/298_presetretire_test.go)，再对照[参考实现](../go/learn/298_presetretire.go)。

## 分开记两本账

第一本按编号记录**现在还能选谁**。第二本按版本键记录**哪些实例仍然存活**。做下面四个动作并在每步后检查两本账。

| 动作 | 可选 | 旧实例引用 | 已清理次数 |
| --- | --- | --- | --- |
| 两个会话使用 | 是 | 2 | 0 |
| 下架 | 否 | 2 | 0 |
| 第一个退出 | 否 | 1 | 0 |
| 第二个退出 | 否 | 0 | 1 |

再归还一次，应保持最后一行。另做一个对照，创建一个新版本却没有会话使用它。此时引用为零，仍在提供选择，所以不能回收。由这两组输入就能推出两个必要条件。

## 进阶实作　仅回收退役且无人使用的版本

```sh
go run ./cmd/learn -deep 298
go test -overlay=./_deep298/overlay.json -v ./internal/preset -run '^TestDeep298'
```

在 `_deep298/registry.go` 重建 [`collect`](../go/internal/preset/registry.go)，用[进阶测试](../go/internal/preset/deep298_test.go)检查。

## 为什么删除索引和执行回调分开

原版 DSH 在 [`unregister`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L113-L123) 先删除定义，激活结束后把版本标成退役。[`join`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L292-L300) 通过作用域的释放钩子归还引用。两条路径都会走到 [`collect`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L174-L178)，条件满足才销毁整个作用域。

到 Go 的 `collect` 看第三个检查。即使已经退役且没人使用，仍要确认索引里是这个实例。函数在锁内摘掉索引，返回一个待执行的清理动作。调用者解锁后再执行它。这样清理函数可以做耗时工作，也不会因再次读取注册表卡住。

[TypeScript 版本](../ts/preset.ts)用集合的 `delete` 返回值判断谁拿到了清理责任。进阶测试直接给旧版本装一个计数回调，最后既要看到索引空了，又要看到回调只执行一次。

[297 预设还在列表里就一定能用吗](297-presetlease.md) ← [全书目录](README.md) → [299 同名换版后子代理继承哪一套](299-presetchild.md)
