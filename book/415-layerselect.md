# 415 安装成功后谁决定插件的启用顺序

店主早就把旧库存插件关掉了。今天只是新增一个报警插件，重启后旧库存却也上线了。工程师检查依赖列表，发现所有包都在，于是把能找到的插件全部启用。这一步把用户的关闭选择丢掉了。

现在让包管理器完成一次混合增删。把安装清单和启用顺序当成两份由不同角色维护的数据。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 415
go test -v ./_work -run '^Test415'
```

打开 `_work/415_layerselect.go`，补全 `PlanBundles`。先读[测试输入和预期](../go/learn/415_layerselect_test.go)，再核对[参考实现](../go/learn/415_layerselect.go)。

## 用两次遍历保留用户意图

从这三条输入出发。`base` 是内置基础层，`tax` 已启用，`disabled` 已安装但没有启用，`paper` 是普通依赖。

| 观察点 | 内容 |
| --- | --- |
| 执行之前的直接依赖 | `[disabled gone tax]` |
| 执行之后的直接依赖 | `[disabled tax stock paper alarm]` |
| 执行之后仍保存在清单中的选择 | `[base gone tax]` |

1. 第一遍沿**已有选择**走。base 不在前后任一依赖列表里，是原有独立配置层，保留。gone 只在旧依赖里，移除。tax 仍是新依赖里的插件，保留。现在是 `[base tax]`。
2. 第二遍沿**新依赖顺序**走。disabled、tax 之前已经装过，直接跳过。stock 有补丁，追加。paper 没有，只保留依赖。alarm 有补丁，追加。
3. 候选列表是 `[base tax stock alarm]`。到这里还没有写磁盘。下一章要检查能不能把它提交给店铺。

为什么需要两个次序？旧选择决定已有插件的相对顺序，新依赖只决定本次新增项的先后。顺序还会影响第 396 章的补丁覆盖结果。

## 用反例检查实现

故意从 `after` 开始重建整张选择列表。这样既会误开 disabled，也会丢掉从未写入 dependencies 的 base。再试一次只交换 stock 和 alarm 的位置，修复后的结果应该只交换末尾两项。用 Go 的 map 收集成员资格很方便，直接遍历 map 输出顺序却没有保证。

## 原版 DSH 怎样处理这一步

- [`previous`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L96-L105)　把不在前后依赖集合中的内置项单列出来，再追踪旧依赖被移除或失去插件声明时的分支。
- [`beforeDeps`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L106-L112)　旧依赖以前可能被用户主动停用，找到让这次安装不去改变旧选择的判断条件。
- [`bundles.includes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L118-L126)　把依赖顺序和启用顺序写成两列，核对本次新增但已经选中的插件为何只会出现一次。

原版通过 `Object.keys` 取得此次依赖顺序，对原选择先筛选、再追加。课程 Go 从清单的 JSON 词元逐个读出依赖键，同时保留 map 供查询。保存时也保留这些键的顺序。TypeScript 读取普通对象键。用于版本核对的直接依赖还包含开发和可选依赖，自动追加配置层只看 `dependencies`。

## 进阶实作　安装成功后谁决定插件的启用顺序

```sh
go run ./cmd/learn -deep 415
go test -overlay=./_deep415/overlay.json -v ./internal/plugin -run '^TestDeep415'
```

编辑 `_deep415/package_cli.go` 中的 `reconcileSelection`。检查[进阶断言](../go/internal/plugin/deep415_test.go)，再对照 [Go 运行时](../go/internal/plugin/package_cli.go)和 [TypeScript 的 `reconcileSelection`](../ts/plugin-cli.ts)。

在 `reconcileSelection` 的回调里记录被检查的名称。disabled 不应该因为安装了别的包再次被检查为新增候选。再把 tax 的清单从有补丁改为普通包，它依然可以作为依赖保留，但应从启用列表中消失。把候选列表交给下一章之前，确认旧切片逐项未变。

[414 为什么先找到一个普通包就不再找插件](414-hostlookup.md) ← [全书目录](README.md) → [416 同批有一个平台不支持其余插件怎么办](416-activateall.md)
