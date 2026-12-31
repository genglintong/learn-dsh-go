# 409 批准一次究竟放行了哪一对版本

库存包 `stock@1.0.0` 要求比当前 DSH 更新的运行时。第一次导出没有库存条目，批准后有了，撤销后又消失。文件里究竟多了什么？为什么批准旧版本不行，撤销旧版本却允许？

在[完整实验](../docs/labs/plugin-command.md)里用同一份合成包复现三次导出。版本豁免会跳过指定组合的兼容性拒绝。它不会修复不兼容代码，也不应替真实插件自动批准风险。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 409
go test -v ./_work -run '^Test409'
```

打开 `_work/409_versionreply.go`，补全 `ApprovalAction`。先读[测试输入和预期](../go/learn/409_versionreply_test.go)，再核对[参考实现](../go/learn/409_versionreply.go)。

## 从请求到可观察的回执

基础练习用 `2.0.0` 表示当前运行时，把上一章解析的 `VersionArgs` 传给 `ApprovalAction`。精确版本检查的结果单独作为 `exact` 输入，实际代码复用[第 329 章](329-exactpair.md)的校验。

| 动作 | 目标运行时 | 明确同意 | 调用 save | 可以打印 |
| --- | --- | --- | --- | --- |
| 允许 | 2.0.0 | 是 | `save(true)` | 保存成功才有 allowed |
| 允许 | 1.0.0 | 是 | 不调用 | 无成功回执 |
| 允许 | 2.0.0 | 否 | 不调用 | 无成功回执 |
| 撤销 | 1.0.0 | 否 | `save(false)` | 保存成功才有 revoked |

1. 检查精确包版本与精确运行时。空值或 `^1` 不能作为这张表里的精确键。
2. 根据动作决定约束。允许会扩大本机可加载的范围，需要当前版本和明确确认。撤销会缩小范围，升级后仍应能删除旧授权。
3. 注入 `save` 这个函数值，记录调用次数和方向。只有它返回空错误，才把成功词交给标准输出。

正式运行时把一对版本放在配置目录的 `compatibility.json` 中。应用下次装配时再读它。正在运行的实例不会仅凭终端打印的 allowed 发生变化。

## 用反例检查实现

让 `save` 返回错误。如果日志已经出现 allowed，脚本会误判授权成功。把成功输出移到持久化之后。进阶测试再把文件改成 `{`，列表命令应该输出可解析的空对象并在标准错误警告。此时修改必须失败，否则一次写入会抹掉无法解读的旧规则。

## 原版 DSH 怎样处理这一步

- [`validatePluginVersionExemption`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L34-L40)　从最后一个分隔符拆出包版本，核对带作用域的名称和范围表达式为何会得到不同结果。
- [`setProfileVersionExemption`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L113-L125)　检查风险确认和运行时一致性只在哪个方向生效，想一想升级后怎样清理旧规则。
- [`writeFileAtomic`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L126-L141)　沿锁内重读、检查可写性、追加或移除、原子写入追踪，找出允许向用户报成功的最早位置。

原版把风险提示和结果分到不同通道，锁内重新读取授权文件，授权去重，撤销最后一项时删除空键。课程复用了 SDK 的兼容性读写逻辑。Go 在 `versionRequest.apply` 中调用 `SetVersionExemption`，TypeScript 由 `applyVersion` 调用 `setProfileVersionExemption`。错误使用固定说明，避免在终端复述损坏文件的内容。

## 进阶实作　批准一次究竟放行了哪一对版本

```sh
go run ./cmd/learn -deep 409
go test -overlay=./_deep409/overlay.json -v ./internal/launcher -run '^TestDeep409'
```

编辑 `_deep409/plugin.go` 中的 `apply`。检查[进阶断言](../go/internal/launcher/deep409_test.go)，再对照 [Go 运行时](../go/internal/launcher/plugin.go)和 [TypeScript 的 `applyVersion`](../ts/launcher-plugin.ts)。

打开进阶测试，找出判定写入成功的三件证据。先看回执，再打开规则文件，然后用新进程导出插件层。仅有第一项时还不能证明装配器使用了它。把测试包从 `1.0.0` 改成 `1.0.1`，保留旧授权，预测新包能否进入默认导出。

[408 补丁坏了怎样还能管理插件](408-manageinit.md) ← [全书目录](README.md) → [410 换了工作目录还能找到原来的安装包吗](410-localarg.md)
