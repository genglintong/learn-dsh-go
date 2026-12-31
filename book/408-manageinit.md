# 408 补丁坏了怎样还能管理插件

先把店铺的 `cordis.patch.yml` 写成一个没有闭合的 `[`。启动应用会解析它，当然会失败。现在要卸载造成故障的插件，如果先照常启动，再调用管理器，谁来帮你把这个坏配置修好？

这一章从磁盘上三种不同的“有”开始。目录存在、包清单存在、应用可以运行，三件事可以分别成立。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 408
go test -v ./_work -run '^Test408'
```

打开 `_work/408_manageinit.go`，补全 `ManagementPlan`。先读[测试输入和预期](../go/learn/408_manageinit_test.go)，再核对[参考实现](../go/learn/408_manageinit.go)。

## 只为管理命令准备必需的文件

在第 393 章，启动器会规范化旧模板。现在要保留现场，不能顺便升级模板。首先只考虑清单是否存在。

| 初始状态 | 请求 | 对 `package.json` 的动作 | 读用户补丁吗 |
| --- | --- | --- | --- |
| 已有店铺清单，补丁坏了 | 查询版本授权 | 保持原样 | 不读 |
| 第一次管理 headless | 查询版本授权 | 建 base 和 headless | 不读 |
| 第一次管理 shop | 查询版本授权 | 只建 base | 不读 |

1. 先检查 `exists`。已存在时返回“不用初始化”。这一层没有权限重新选择用户的插件。
2. 用 Go 的 `selected, known := templates[name]` 分开“模板不存在”和“模板明确选了空列表”。只有前一种情况使用基础模板。
3. 用 `slices.Clone` 复制内容。读者修改新清单时，不能把下一家店的初始模板一起改了。

再把判断搬到文件系统。先拿不随目录替换而移动的配置锁，再拿包清单锁，**在锁里面**检查文件是否存在。两个进程同时准备同一家店时，后进来的进程必须重新观察前一个进程的结果。

## 用反例检查实现

先在加锁前缓存一个 `missing=true`。甲创建清单并添加库存插件。乙等待结束后仍相信旧判断，重新初始化模板，就可能丢掉甲的结果。正确顺序是取得锁后再看文件，并让创建函数对已有文件保持幂等。把 `cordis.yml` 预先写成 `old`，管理操作结束后它仍得是 `old`。

## 原版 DSH 怎样处理这一步

- [`runPluginCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L597-L609)　沿创建目录、获得清单锁、再次确认文件是否存在这三步，推导两个管理进程谁负责首次初始化。
- [`PROFILE_TEMPLATES`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/plugin.ts#L43-L51)　同一个初始化入口分别传入内置与自定义名称，比较模板和默认插件列表在哪一步分开。
- [`initProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L227-L247)　找到生成包清单、用户补丁和工作区设置的三个分支，核对哪些已有内容会保持原样。

原版 CLI 的规则管理和包管理都在清单锁下初始化。课程多一把目录外的锁，协调第 394 章的目录替换。Go 直接调用文件级管理能力，TypeScript 将读取清单的 `ProfileFiles` 与会读取运行中状态的 `Inventory` 分开。两端都不会为了一个查询去执行应用插件。初始化模板的注释与原版略有不同，测试检查文件所表达的行为。

## 进阶实作　补丁坏了怎样还能管理插件

```sh
go run ./cmd/learn -deep 408
go test -overlay=./_deep408/overlay.json -v ./internal/launcher -run '^TestDeep408'
```

编辑 `_deep408/plugin.go` 中的 `ensurePluginProfile`。检查[进阶断言](../go/internal/launcher/deep408_test.go)，再对照 [Go 运行时](../go/internal/launcher/plugin.go)和 [TypeScript 的 `ensurePluginProfile`](../ts/launcher-profile.ts)。

按[管理实验](../docs/labs/plugin-command.md)运行 `version-exemptions`。找出新生成的清单、`cordis.patch.yml` 与 `pnpm-workspace.yaml`，确认没有 `cordis.yml` 和 `compatibility.json`。在 Go 进阶测试里分别把清单预置为一个普通文件和一个目录。前者要保留，后者必须明确报错。

[407 为什么风险开关不能写两次](407-versionargs.md) ← [全书目录](README.md) → [409 批准一次究竟放行了哪一对版本](409-versionreply.md)
