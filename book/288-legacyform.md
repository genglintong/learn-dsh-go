# 288 旧设置怎样只导入一次

旧版把设置集中保存在一个文件里。新版每个插件自己拥有字段。现在把旧文件逐节交给插件，第一次看起来没问题。用户第二天改了分数，重启又变回昨天的数值。哪里少了一步？

在 `go` 目录运行

```sh
go run ./cmd/learn 288
go test -v ./_work -run '^Test288'
```

在 `_work/288_legacyform.go` 补全 `LegacySection`。先读[用例](../go/learn/288_legacyform_test.go)，再对照[参考实现](../go/learn/288_legacyform.go)。

## 先确定谁来接收

把旧文档想象成一组有名字的对象。普通节沿用原名称。`ui-developer-tools` 交给 `ui-settings`，`ui-onboarding` 交给 `ui-settings-general`。旧的 `shell` 在 Windows 和其他平台由不同的插件负责。这里判断的是当前宿主的平台，不能靠读取文件名猜测。

若简单地在每次启动时读一遍旧配置，它永远拥有最后一次写入权。先把旧文件标记成已导入，再依次调用正常的 `update`。某节没有对应插件时，其他节仍有机会继续。这样做有代价，认领之后若进程突然退出，剩下的节不会自动补跑。要能审查保留下来的原件。

## 进阶实作　迁移旧配置节的名称

```sh
go run ./cmd/learn -deep 288
go test -overlay=./_deep288/overlay.json -v ./internal/settings -run '^TestDeep288'
```

在 `_deep288/import.go` 重建 [`sectionName`](../go/internal/settings/import.go)，用[进阶测试](../go/internal/settings/deep288_test.go)检查。

## 原版 DSH 与课程怎样认领

[`LEGACY_SECTION_ENTRIES`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L200-L206) 是改名表。[`importLegacyDocument`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L241-L249) 由原版加载完成后的流程调用，先重命名旧文件，再读内容。[`update`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L248-L257) 所在循环把每一节单独交给服务。遇到未知节时不会让后面的已知节全部失败。

Go 的 [ImportLegacy](../go/internal/settings/import.go) 和 [TypeScript 对照](../ts/settings.ts) 只接受显式提供的目录。为了保护读者资料，课程没有给用户主目录安排自动迁移。它先检查文档，再通过文件硬链接独占创建 `.imported` 标记，已有标记时保留两份文件并报错。需要文件系统支持同卷硬链接。

运行 `go test -v ./internal/settings -run '^TestSettingsLegacy$'`。实验只操作随机临时目录，两节写入、一节跳过。再次放入一份模拟旧文档，旧标记应保持不变，分数仍为 7。不要拿自己的真实设置尝试。

[287 旧表单凭什么能覆盖刚写的值](287-staleform.md) ← [全书目录](README.md) → [289 怎样让调用者知道该刷新还是改输入](289-formremote.md)
