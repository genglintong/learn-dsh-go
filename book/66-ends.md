# 66 只给十个 token，怎么同时看清开头和结尾

一份很长的构建日志，开头是执行命令，最后一行是报错。只留前半截，模型会再跑一次构建去找错误。现在约定给两头合计 10 个估算 token，先不算提示。用 `abcd中😀efgh` 模拟它，你会留下哪些字符？

## 写两个方向相反的循环

在 `go` 目录运行，先读 [Test66](../go/learn/66_ends_test.go)，再打开 `_work/66_ends.go`。

```sh
go run ./cmd/learn 66
go test -v ./_work -run '^Test66'
```

第 65 章说一个非空文本块至少要 5。现在头尾各有 5，各能放 4 个 UTF-16 单元。在纸上把 `text` 当作还没有被选中的部分。

| 动作 | Head | 还没被选中 | Tail |
| --- | --- | --- | --- |
| 起点 | 空 | abcd中😀efgh | 空 |
| 头部再加“中”就会超 | abcd | 中😀efgh | 空 |
| 尾部再加表情就会超 | abcd | 中😀 | efgh |

中间剩 2 个码点，`Missing` 要填 7，原因是后面给模型的提示按文件字节计。

1. 先写头部。每次解出第一个码点，将它暂时追加到候选字符串。`MeasureText(next).Tokens` 超过 `(budget+1)/2` 就停下。通过后才从 `text` 移走相应字节。
2. 尾部从剩下的 `text` 解最后一个码点，把它放在已选尾部的**前面**。给尾部的份额是 `budget/2`。预算 9 分成 5 和 4，`abc😀xyz` 就只留下头部 `abc`。
3. 试试让尾部从原字符串重新开始读。`abcdef` 会变成 `abcd` 加 `cdef`，重复两个字母。修复后尾部只剩 `ef`，省略量应该等于零。
4. 把 `abc😀xyz` 的预算从 10 改成 11。头部得到 6，恰好能装下全部 8 个单元。尾部此时必须为空。

[Go 参考实现](../go/learn/66_ends.go)刻意逐字重算，方便下断点。真实长日志用 [Retain](../go/internal/spill/retain.go) 先整块取，到边缘才调用上一章的 `FitText`。这个函数接收的是**已经扣掉提示**的额度，短输出本来就能直接展示时不会调用它。

## 原版 DSH 怎么处理图片夹在文字中间的情形

读 [`retainContent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/retention.ts#L48-L74)，如果遇到一张放不下的图，这个方向就在这里停。[`headCharacters`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/retention.ts#L75-L93) 记录头部已经用掉的文本长度，防止尾部重复。[`omittedBytes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/retention.ts#L94-L103) 对文字算字节，图片另数张数。[TypeScript 对照](../ts/spill-policy.ts) 保留相同的块顺序。Go 用字节偏移记录已经展示的部分，TS 用 UTF-16 单元，别把两种下标互传。

## 进阶实作　先选头再选尾

```sh
go run ./cmd/learn -deep 66
go test -overlay=./_deep66/overlay.json -v ./internal/spill -run '^TestDeep66'
```

[进阶测试](../go/internal/spill/deep66_test.go)

依次放入 `ABCD`、一张定价 19 的图、`中😀`、`EFGH`，预算给 20。头部取第一块花 5，装不下图就停。尾部按反方向依次取最后两块花 10，交付前要再翻回原顺序。最终省略 **0 字节、1 张图**。如果把“省略 0 字节”当作“没有省略”，模型会丢掉唯一的取图线索。

原版 [`fullText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/index.ts#L79-L89) 用路径、格式和尺寸代替图片本身。这个引用依赖附件仓库。[跨进程用例](../tests/sdk-spill.mjs) 先保存图，删掉临时项目的原图，再恢复会话，用 `read_image` 读回并检查下一份请求里的图像。还有一个容易误诊的例子。带像素密度信息的 PNG 被我们多转了一次格式，导致引用变化。对照 [`carriesRetainedMetadata`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/image.ts#L52-L61) 和 [`canPassThroughNormalization`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/normalization.ts#L36-L49)，密度字段本身并不要求重编码，文本备注等信息仍需处理。课程只验证列出的图片分支。

[65 字节、字符和估算 token 到底在数什么](65-units.md) ← [全书目录](README.md) → [67 连取回地址都放不下时，模型应该看到什么](67-footer.md)
