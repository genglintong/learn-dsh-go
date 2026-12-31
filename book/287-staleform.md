# 287 旧表单凭什么能覆盖刚写的值

两个人打开同一张表单，都看见版本 0。甲把分数改到 7，乙把分数改到 9。即使有文件锁，两个写入完全串行，最后也可能只剩 9。锁保证顺序，却不知道乙做决定时有没有看见甲的改动。

在 `go` 目录运行

```sh
go run ./cmd/learn 287
go test -v ./_work -run '^Test287'
```

在 `_work/287_staleform.go` 补全 `SaveForm`。先读[用例](../go/learn/287_staleform_test.go)，再对照[参考实现](../go/learn/287_staleform.go)。

## 让外部写入发生在最难察觉的地方

先读一张 4 分的表单，记住版本 0。把程序停在准备拿锁的位置。这时另一位编辑者绕过当前进程，在磁盘上写入 7 分。进程缓存里仍然是 4 分。

1. 获得写入权，重新读取文件，先让配置编辑器接纳盘上的 7 分。
2. 在编辑回调内部重新生成描述。版本现在为 1。比较请求携带的 0 与当前的 1，返回冲突，跳过后续写入。
3. 重新读取 7 分。若仍然打算改成 9，就带上新版本 1 再提交。下一次读取应是 9 分、版本 2。

练习把磁盘最新版本作为输入，真实文件只包含配置。版本由设置服务比较两次原始快照得出。省略期望版本就没有这道条件检查，客户端要防止误覆盖时应显式带上。

## 进阶实作　在写锁内比较表单版本

```sh
go run ./cmd/learn -deep 287
go test -overlay=./_deep287/overlay.json -v ./internal/settings -run '^TestDeep287'
```

在 `_deep287/forms.go` 重建 [`write`](../go/internal/settings/forms.go)，用[进阶测试](../go/internal/settings/deep287_test.go)检查。

## 逐层走进原版 DSH 的锁

[`exclusive`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L209-L216) 负责文件写入互斥，装有热更新插件时还要和重载排队。[`synchronize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L221-L227) 重新读取并协调补丁。如果目标实例已经消失，连编辑回调也不应进入。[`SettingsConflictError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L391-L399) 出现在回调内部，这个位置决定了比较的是哪份数据。

对照 [Go 的编辑器](../go/internal/profile/editor.go) 和 [TypeScript 的写入](../ts/settings.ts)。把比较移到拿锁之前，`TestDeep287Lock` 就能重现误覆盖。再运行 `go test -race ./internal/settings -run '^TestSettings(Conflict|Concurrent)$'`。十二个写者拿着同一版本，只应有一个生效。竞态检测通过说明没有被检测到的内存竞争，最后这个成功数才直接验证了保存语义。

[286 内容看起来相同版本也会变吗](286-formversion.md) ← [全书目录](README.md) → [288 旧设置怎样只导入一次](288-legacyform.md)
