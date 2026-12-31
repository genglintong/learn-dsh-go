# 266 文件刚读过为什么还会改错

写者已经排好队，价格还是可能改不动。你在本层把 12 改成 15，命令行临时指定的 20 却始终排在最后。另一天，有人用普通文本编辑器把文件里的 12 改成 18，那个编辑器根本不知道我们的锁。两种情况都应阻止旧草稿落盘，应该在哪一步发现它们？

在 `go` 目录运行

```sh
go run ./cmd/learn 266
go test -v ./_work -run '^Test266'
```

在 `_work/266_patchguard.go` 补全 `CheckedEdit`。先读[用例](../go/learn/266_patchguard_test.go)，再对照[参考实现](../go/learn/266_patchguard.go)。

## 保存前给四个值起名字

| 名字 | 从哪里来 | 这次看见什么 |
| --- | --- | --- |
| `before` | 取得锁后刚读的文件 | 12 |
| `proposed` | 读者希望本层写入的值 | 15 |
| `effective` | 把候选放回整个加载顺序所得的值 | 15 或 20 |
| `current` | 写入前最后一次读取同一路径 | 12 或 18 |

先比较 `proposed` 与 `effective`。若试算结果是 20，成功保存 15 也不能兑现此次操作。再比较修改前后两次读到的文件。若已经变成 18，把旧草稿里的 15 写入就会丢失新的修改。

故意只保留其中一项比较。观察一个场景被拦截而另一个仍放行。仅仅在失败时打印一句“配置冲突”，很难定位漏掉了哪一项。

## 进阶实作　保护修改期间出现的更新

```sh
go run ./cmd/learn -deep 266
go test -overlay=./_deep266/overlay.json -v ./internal/profile -run '^TestDeep266'
```

在 `_deep266/editor.go` 重建 [`commit`](../go/internal/profile/editor.go)，用[进阶测试](../go/internal/profile/deep266_test.go)检查。

## 两个独立编辑器如何协作

在进阶测试中，甲乙都从 `base` 开始。甲先写 `other`，轮到乙时，它的回调必须看到 `other`，同一时刻继承值仍是 `base`。乙随后写 `latest`。最后一个用例会在回调中模拟外部改动，保存应失败并留下外部文件。

```sh
go test -v ./internal/profile -run '^(TestDeep266Commit|TestProfileOverlay|TestProfileRestore)$'
```

## 原版 DSH 如何识别被盖住的配置

[`synchronize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L221-L227) 在锁内重读补丁并协调旧的条目引用。随后 [`readProfilePatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L268-L271) 带着替换后的文档重新组装各层。检查 [`effective`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L271-L277)，它会拒绝用户配置或命令行遮住目标的情况。对照 [TS 的 commit](../ts/profile.ts) 与 Go 版 `commit`。

课程另加了原文件字节比较，可识别最后一次读取之前出现的外部修改。比较与重命名之间仍有时间间隔。想彻底避免合作写者互相覆盖，它们需要采用同一把锁。

[265 同一个进程为什么会误删自己的锁](265-lockrelease.md) ← [全书目录](README.md) → [267 文件已替换就算改成功了吗](267-reactivate.md)
