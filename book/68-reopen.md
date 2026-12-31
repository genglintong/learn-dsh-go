# 68 搜索结果存好以后，重启还能接着读吗

上次 `grep` 找到三个匹配，模型只看到第一个。退出后有人改了文件。重新打开会话，你让它“接着读第三个”或者“看看现在还有没有”，应该得到一样的答案吗？

## 先把页长和结果大小分开

在 `go` 目录运行，先读 [Test68](../go/learn/68_reopen_test.go)，再打开 `_work/68_reopen.go`。

```sh
go run ./cmd/learn 68
go test -v ./_work -run '^Test68'
```

[示例配置](../examples/spill.patch.yml) 把 `grepMaxMatches` 设为 1，单行只给 6 个字节。`spill-local` 管存放地点，第 67 章的 `spill-policy` 还会对已经排好版的回执单独计价。哪怕一页很短，也可能已经少了两条命中。

写 `FinishPage` 时，先让 `Page` 是 `p1`，`Complete` 是 `p1\np2`，传入的函数记录自己拿到了什么。

1. 如果后置检查拦住了回执，立即返回 `blocked`。这时搜索已经执行，另存一份内容的动作却不应发生。试着把 `save` 移到第一行，测试会报多写了一次。
2. 如果全部装得下，只返回原页。已接受且分页时才调用保存函数，传入完整清单。如果传入了首屏，下一次读只能反复读到同一条。
3. 保存失败，原来的搜索仍然有效，让模型缩小范围。保存成功才能给出地址。对照[Go 参考实现](../go/learn/68_reopen.go)。练习用短字符串代表提示，真实工具会带上取回的方式。

## 原版 DSH 在哪里决定保存

从 [`acceptedDirectCallValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L342-L349) 进入。先确认是已接受的直接调用，再走 [`previewedAll`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L346-L361)，只去掉条数限制，**每一行仍采用预览**。[`trySaveFormattedResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/search-core.ts#L355-L385) 取执行现场的会话标识，遇到存储不可用就回退，最终由 [`formatGrepOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L217-L228) 告诉模型下一步能做什么。换成 [`glob-results.txt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L366-L382) 时，写入的是排好序的全部路径，首屏抽样不会重排这份文件。

对照 [Go 的搜索输出](../go/internal/search/render.go)、[formatTool](../go/cmd/dsh/sdk_spill.go) 和 [TS 的工具实现](../ts/sdk-search.ts)。调用工具时留下生成清单的函数。后置检查通过才让它保存当时的匹配，不会等到下次 `read` 再跑一次 `grep`。要跨进程读回，课程里给两次启动配置相同的专用根目录，用同一会话打开。默认的私有临时目录只随当前进程复用。

## 进阶实作　启动两个独立进程

```sh
go run ./cmd/learn -deep 68
go test -overlay=./_deep68/overlay.json -v ./cmd/dsh -run '^TestDeep68'
```

[进阶测试](../go/cmd/dsh/deep68_test.go)

这个测试真的跑两次 Go SDK，脚本模型只决定发什么请求。临时 `price.go` 起初有三行，依次是 `X中😀end`、`Xtwo`、`Xthree`。把日志中的五次请求逐一画出来。

| 进程 | 请求 | 回执或下一步 |
| --- | --- | --- |
| 一 | 1 | 请求 `grep X` |
| 一 | 2 | 只见首条和存档地址，测试从磁盘核对三条，再让进程结束 |
| 两次之间 | 无 | 宿主把源文件改成 `changed`，保留会话、存档和相同配置 |
| 二 | 3 | 恢复，要求 `read` 旧地址，从第 6 行取 1 行 |
| 二 | 4 | 看见 `6: Line 3: Xthree`，再发一次 `grep X` |
| 二 | 5 | 当前项目返回 `No matches found` |

为什么从第 6 行取？标题、空行、相对路径各占一行，后面才是三条记录。试着把偏移改成 3，拿到的会是 `price.go`。第一条记录里 `X中` 占 4 个字节，剩下 2 个字节放不下表情，所以清单里也只有 `X中 (line truncated)`。想看完整源码，要回到原文件的 `read`，并留意它可能已被修改。

继续做一次反证。把保存挪到后置检查之前，或让存档读取也走通用裁剪，分别用[原版及双端同题](../tests/sdk-spill.mjs)里被阻止的结果和小预算读取用例定位错误。[对照表](../docs/original-dsh.md#超长结果如何保存和回读)列出了测试覆盖的边界。

[67 连取回地址都放不下时，模型应该看到什么](67-footer.md) ← [全书目录](README.md) → [69 改完最后一项，为什么要重发整张任务清单](69-checklist.md)
