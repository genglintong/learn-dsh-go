# 358 加载时文件又被保存了一次

你在 10 毫秒时发现 v2，插件还在初始化，第 11 毫秒编辑器又写入 v3。初始化成功后如果重新读取磁盘，记录会写成 v3，进程用的却仍是 v2。这是一次丢失的更新。现在要保证下一轮仍能看到 v3。

在 `go` 目录运行

```sh
go run ./cmd/learn 358
go test -v ./_work -run '^Test358'
```

在 `_work/358_keepsample.go` 补全 `RememberSample`。先读[用例](../go/learn/358_keepsample_test.go)，再对照[参考实现](../go/learn/358_keepsample.go)。

## 把加载过程摊成一条时间线

| 时点 | 运行中 | 磁盘 | 可用证据 |
| --- | --- | --- | --- |
| 之前 | v1 | v1 | 上次成功的记录 |
| 比较 | v1 | v2 | 本轮刚看到的样本 |
| 初始化期间 | v1 | v3 | 正在处理的是 v2 |
| 初始化完成 | v2 | v3 | 最多确认到 v2 |

先处理必须推迟的路径，它们仍在使用 v1。再看本轮是否比较过，比较过就按证据写 v2。只有新加入、没有样本的路径需要查看当前文件，且它的写入时间不能晚于采样点。这里的空记录代表下次还要检查。

原版 DSH 在 [`comparedAt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L942-L954) 取文件系统的时间。[`observe`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/module-files.ts#L96-L114) 在三条分支之间按这个优先级取值。收尾处的 [`retained`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L985-L996) 从等待重启的路径中生成，免得刚才明明选择了保留旧代码，下一轮却不再提示。

## 进阶实作　保住尚未应用的改动

```sh
go run ./cmd/learn -deep 358
go test -overlay=./_deep358/overlay.json -v ./internal/hmr -run '^TestDeep358'
```

在 `_deep358/files.go` 重建 [`Observe`](../go/internal/hmr/files.go)，用[进阶测试](../go/internal/hmr/deep358_test.go)检查。

## 用两次写入复现一次丢失

在进阶测试里找到 `check := f.Compare(paths)`。先写 v2，再保存它返回的 `Seen`，中间写入 v3，最后才调用 `Observe`。不需要让两个协程争时间，按这条顺序就复现了同样的交错。

Go 的 `before, ok := options.Seen[path]` 有意保留了第二个返回值。文件消失过也算已经比较过，不能拿空值充当没有这条记录。对照 [TS 的 Map.has](../ts/hmr.ts)，再把 `Retained` 的判断移到 `Seen` 后面，观察待重启用例怎样错误地吞掉了 v2。

最后移除一个插件，传入空路径集。记录表应随活跃模块一起收缩，下一次重新加入时才会按照首次发现的规则处理。

[357 时间戳没变为什么还要换插件](357-filemark.md) ← [全书目录](README.md) → [359 监听一个还没有创建的配置文件](359-watchroot.md)
