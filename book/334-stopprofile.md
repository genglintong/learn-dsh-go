# 334 已经停用为什么还提示先停止宿主

上一章表格第三行，文件已改，宿主需要重启。管理员现在想把包文件删掉，后面的请求却还可能调用当前进程里的库存实例。停用决定下一次如何加载，卸载会改变眼下可以读取的文件。

在 `go` 目录运行

```sh
go run ./cmd/learn 334
go test -v ./_work -run '^Test334'
```

在 `_work/334_stopprofile.go` 补全 `CanUninstall`。先读[用例](../go/learn/334_stopprofile_test.go)，再对照[参考实现](../go/learn/334_stopprofile.go)。

## 三道检查分别保护谁

1. 先确认包属于当前配置并允许移除。随程序分发的基础依赖不能由单个配置决定。
2. 没有热更新时，核对本次启动是否曾载入它。用户刚取消选择，启动时保存的那份清单不会跟着改。
3. 有热更新时，尝试停用并检查实际实例。重载可以暂缓，不能凭“已收到停用请求”推断资源已释放。

练习只输出能否继续。把第三种情况的 `active` 改成真，预期依旧禁止移除。

## 进阶实作　验证卸载前的占用检查

```sh
go run ./cmd/learn -deep 334
go test -overlay=./_deep334/overlay.json -v ./internal/plugin -run '^TestDeep334'
```

在 `_deep334/manager.go` 重建 [`RemoveBundle`](../go/internal/plugin/manager.go)，用[进阶测试](../go/internal/plugin/deep334_test.go)检查。

## 盯住最后一个不该发生的动作

进阶测试注入一个计数用的卸载函数。先把 `extra` 从下一次启动选择里移走，再尝试卸载它，得到 `stop-profile`。试着移除 `core`，得到 `not-removable`。两个请求都不能触发卸载函数。另看 [TestProfileInUse](../go/internal/plugin/manager_test.go)，即便热更新回调存在，仍被占用也会报 `bundle-in-use`。

原版 DSH 的 [`removeBundle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1194-L1203) 先检查管理权和启动事实，保存 [`contributions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1204-L1213) 再停用，防止停用后找不到要核对的条目。直到确认释放才进入 [`runPnpm`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1218-L1224)。对照 [TS 的 removeBundle](../ts/plugin-profile.ts)。本章用注入函数验证调用边界和顺序，测试不删除机器上安装的任何包。

[333 操作失败了配置文件会不会变](333-applychange.md) ← [全书目录](README.md) → [335 操作失败时日志能写原始输入吗](335-operationname.md)
