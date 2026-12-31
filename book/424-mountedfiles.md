# 424 空配置会让写工具重新出现吗

想把配置清空，有人写了 `config: {}`。下一次任务中，原先消失的 `write` 又被列出来，模型甚至成功写出了收据。这一次不需要修改代码就能重现。打开[从店铺到收据](../docs/labs/tool-activation.md)，只运行最后一组，再回来解释原因。

先区分三种输入。未提供配置时，最小 SDK 会沿用模板。写下空对象时，插件要用自己的默认值补全开关。写下 `disabled: true` 时，文件插件整行不参与注册。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 424
go test -v ./_work -run '^Test424'
```

打开 `_work/424_mountedfiles.go`，补全 `FileOffer`。先读[测试输入和预期](../go/learn/424_mountedfiles_test.go)，再核对[参考实现](../go/learn/424_mountedfiles.go)。

## 让模板和插件分别回答一次

小练习只展示读文字、读图片和写文件三个工具。真实链路再加上编辑和补丁两项。下面假定模板提供了图片工具依赖的附件存储，且没有更外层的工具过滤。

| 输入 | 文件工具的实际声明 |
| --- | --- |
| 保留最小 SDK 原配置 | `read_image` |
| `config: {}` | `read`、`read_image`、`write`、`edit`、`apply_patch` |
| `config: {edit: false}` | `read`、`read_image`、`write` |
| `config: {edit: false, applyPatch: true}` | `read`、`read_image`、`write`、`apply_patch` |
| `disabled: true` | 空 |

1. 先看 `disabled`。整行被关闭时立即返回。现在不需要考虑配置里的开关。
2. 对未禁用的行，分清 `config == nil` 和 `len(config) == 0`。Go 的空 map 与 nil map 长度都为零，只有第一种判断能区分这两个输入。
3. 显式提供配置时，按固定顺序读取开关。`flag, set := config[key]` 中的 `set` 区分未填写和显式关闭。写进 YAML 的 `readImage` 在模型接口中叫 `read_image`。
4. 进阶版还要决定 `applyPatch`。如果用户填了它，使用用户值。如果没填，跟随 `edit`。它没有跟随 `write`。

下面这份修改只打开文件插件中的文字读取。留意省略的 `applyPatch` 怎样被决定。

```yaml
- id: tool-fs
  config: {read: true, readImage: false, write: false, edit: false}
```

## 用反例检查实现

把禁用分支改成返回空指针。再检查 [Go 的实际绑定位置](../go/cmd/dsh/sdk_session.go)和 [TS 的会话工具](../ts/sdk.ts)。在课程的最小 SDK 路径上，缺省配置仍保留读图片的默认分支。为了明确关闭全部工具，需要交付一份所有开关都为假的配置。

还要核对可选的包清单。只改工具目录，可能导致清单仍声称 `tool-fs` 在运行。测试把清单发送给本机回环接收端，在同一份请求里核对两个集合。

## 原版 DSH 怎样处理这一步

- [`Config`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/index.ts#L48-L58)　先读文件插件的布尔开关默认值，再看最小 SDK 模板显式写入了哪些 false。两者在哪一步生效？
- [`resolveConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/index.ts#L63-L69)　省略开关时查看插件自己的默认值。另找出 applyPatch 为什么会在缺失时跟随 edit。
- [`applyWriteTool`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/index.ts#L94-L111)　追踪 read_image 依赖的附件存储和写工具的注册条件，确认注册前还有哪些开关必须成立。

原版 `Config` 为多个开关填充默认值，`resolveConfig` 补上 `applyPatch`，`apply` 根据依赖和开关调用不同的注册函数。读图片还需要附件存储。课程宿主实现了这些受控入口，运行时真实请求已经核对了表中的文件工具组合。

文件工具集合只是一部分能力。关闭 `write` 不会同时关闭 Bash 或其他潜在的文件访问路径。要限制整个进程还得检查工具目录、权限策略与操作系统的隔离范围。

## 进阶实作　空配置会让写工具重新出现吗

```sh
go run ./cmd/learn -deep 424
go test -overlay=./_deep424/overlay.json -v ./cmd/dsh -run '^TestDeep424'
```

编辑 `_deep424/sdk_files.go` 中的 `resolve`。检查[进阶断言](../go/cmd/dsh/deep424_test.go)，再对照 [Go 运行时](../go/cmd/dsh/sdk_files.go)和 [TypeScript 的 `fileConfig`](../ts/project-files.ts)。

依次让 `resolve` 返回缺省、全关、显式空对象三种结果。进阶测试会核对五个开关。再把 `edit` 设为 false，只添加 `applyPatch: true`，观察为什么可以独立打开补丁工具。用[回环契约](../tests/cli-bundle-boot.mjs)中的 `replaces the whole file config` 继续追到模型请求。

[423 改了文件工具的配置，为什么还是不能用](423-flagrow.md) ← [全书目录](README.md) → [425 模型硬要写，谁保证文件没被改](425-missingwrite.md)
