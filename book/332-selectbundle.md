# 332 一个坏包为什么还能被停用

用户升级以后，旧库存包 `extra` 已经无法加载。现在他只想让宿主跳过它。假如每次点击开关都先验证整个包能运行，管理员连关闭它的办法都没有。

在 `go` 目录运行

```sh
go run ./cmd/learn 332
go test -v ./_work -run '^Test332'
```

在 `_work/332_selectbundle.go` 补全 `ChooseBundle`。先读[用例](../go/learn/332_selectbundle_test.go)，再对照[参考实现](../go/learn/332_selectbundle.go)。

## 从一次故障恢复开始写

从 `[core, extra]` 出发，设 `extra` 已损坏，`core` 负责管理。先停用 `extra`，剩下 `[core]`。紧接着重新启用，就应因准备检查失败而保持原状。把目标换成管理器 `core`，又应因管理保护而拒绝。

最后给一份可用的 `fruit`。第一次启用追加到末尾，第二次启用不得产生副本。每一步先问当前是否选中，再根据新目标决定要验证哪些事实。即使它已经在列表里，显式启用仍要求它能用。

## 进阶实作　按顺序变更选择并检查依赖

```sh
go run ./cmd/learn -deep 332
go test -overlay=./_deep332/overlay.json -v ./internal/plugin -run '^TestDeep332'
```

在 `_deep332/manager.go` 重建 [`selectBundle`](../go/internal/plugin/manager.go)，用[进阶测试](../go/internal/plugin/deep332_test.go)检查。

## 原版 DSH 的写入和后续应用

从 [`setBundleEnabled`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L993-L997) 进入。[`selectBundle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1316-L1326) 在启用时检查平台、版本和条目，停用已有包时改查 [`protectsManager`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1329-L1336)。确认安全后才比较新旧列表，发生变化才替换配置清单。已有的其他字段仍归配置所有者管理。

Go 进阶题用临时目录里的 `package.json` 和包内补丁。停用后重读清单核对顺序，再重新启用两次。除了不重复写入，它还要返回 `managed` 这个需要核对的条目编号，交给后续重载。对照 [TS 的 Manager](../ts/plugin-profile.ts)，比较同一过程什么时候保存、什么时候重载。原版另有客户端模块发布步骤，课程这里先验配置及实际状态回执。

[331 为什么能撤销旧授权却不能新增](331-grantversion.md) ← [全书目录](README.md) → [333 操作失败了配置文件会不会变](333-applychange.md)
