# 437 文字、链接和图片怎么排回原位

编辑器一次发来“读”、价签链接、一张照片和“多少钱”。如果把所有文字先拼成一句，再把图片堆在最后，第二句指向的图片就可能变了。若看到 `file:///p` 就读取文件，还会绕过工具的审批和记录。

这一章让连接只做输入转换。实际读文件仍要由已授权的工具完成。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 437
go test -v ./_work -run '^Test437'
```

打开 `_work/437_acpblocks.go`，补全 `JoinDeskInput`。先读[测试输入和预期](../go/learn/437_acpblocks_test.go)，再核对[参考实现](../go/learn/437_acpblocks.go)。

## 第五步　保留块之间的边界

用 `strings.Builder` 做一个临时文字区，再用切片存放已经定序的内容。按编辑器给出的数组从左向右走一次。

| 下一块 | 临时文字区 | 已输出的类型 |
| --- | --- | --- |
| “读” | 读 | 空 |
| 价签链接 | 读、换行、转义后的链接、换行 | 空 |
| 图片 | 空 | text、image |
| “多少钱” | 多少钱 | text、image |
| 输入结束 | 空 | text、image、text |

先写 `flush` 闭包。它只负责把非空缓存交给结果，随后重置缓存。另用 `visible` 判断整条消息是否有可见内容。这样纯空格不能单独提交，同时保留图片两边有意义的空白。

## 用反例检查实现

第一次先漏掉循环后的 `flush()`。测试会精确指出最后的问句消失了。修复后再追加一个音频块。此时切片里已经有了图文，但调用者必须收到 `nil, false`。在接受完整输入前不要把这个临时切片交给模型。

小练习用字符串 `label` 代替已接收的图片，关注次序。不要用它检验任意图片是否可解码。

## 原版 DSH 怎样处理这一步

- [`admitAcpPrompt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/content.ts#L123-L148)　在写入附件以前先收集图片。注意最后一个块不合法时函数为何不能返回前面的文字。
- [`resourceLinkText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/content.ts#L107-L109)　核对名字和 URI 怎样转义、换行加在哪里，确认这里没有打开资源指向的文件。
- [`flushText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/content.ts#L167-L199)　遇到图片时先清空之前暂存的文字，遍历完成再冲刷一次。引用数组的索引只在图片分支递增。

原版先校验类型、确认路由、批量存储图片，再按原数组的顺序还原消息。Go 的 `Content` 先在内存完成转换，`acpAgent.Prompt` 再进入已有附件流程。TS 的 `content` 同样把内容转换和发布拆开。两种顺序都要确保无效的末尾块不会促成半条用户消息。

## 进阶实作　文字、链接和图片怎么排回原位

```sh
go run ./cmd/learn -deep 437
go test -overlay=./_deep437/overlay.json -v ./internal/acp -run '^TestDeep437'
```

编辑 `_deep437/session.go` 中的 `Content`。检查[进阶断言](../go/internal/acp/deep437_test.go)，再对照 [Go 运行时](../go/internal/acp/session.go)和 [TypeScript 的 `content`](../ts/acp-input.ts)。

`YQ==` 表示一个字节。它能通过 Base64 这一层，不能充当一张有效 PNG。运行进阶题后，再从仓库根目录执行 `node --test --test-name-pattern='^DSH acp .*image' tests/contract.mjs`，用有效的图片夹具经过真实附件和回环模型。记录两层测试分别有权证明什么。

[436 插入新会话以后翻页会不会重复](436-acppage.md) ← [全书目录](README.md) → [438 切换模型后推理档位该跟谁走](438-acpchoice.md)
