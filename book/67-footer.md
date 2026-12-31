# 67 连取回地址都放不下时，模型应该看到什么

先看一个反直觉结果。逐步降低展示额度，你会先看到首尾和地址，然后只看到地址，再往下调，整段正文却回来了。保存失败时也一样。为什么一个控制长度的选项会允许这种结果？

## 先画出三条可以交付的回执

在 `go` 目录运行，先读 [Test67](../go/learn/67_footer_test.go)，再打开 `_work/67_footer.go`。

```sh
go run ./cmd/learn 67
go test -v ./_work -run '^Test67'
```

把 `abcd` 重复 100 次，正文要 `4+400/4=104`。用一个函数假装存盘，让它返回固定的八个字符 `12345678` 作为整条取回提示。测试同时记录调用次数。这样你能区分“没尝试写文件”和“文件写好了，但提示太长”。

| 上限 | 尝试保存 | 模型得到什么 | 走到这一步的原因 |
| ---: | ---: | --- | --- |
| 104 | 0 | 原文 | 恰好放下 |
| 36 | 1 | 首尾、间隔和提示 | 留给正文 22 |
| 23 | 1 | 有正文的预览 | 余 9，头部分到 5，至少能放一个非空块 |
| 22 | 1 | 仅提示 | 余 8，一头 4，放不下任何非空文本 |
| 6 | 1 | 仅提示 | 八个字符恰好要 6 |
| 4 | 1 | 原文 | 地址也传不过去，裁掉正文会失去恢复线索 |

打开[Go 参考实现](../go/learn/67_footer.go)，从这几步重写 `PlanNotice`。

1. 先处理 `read` 和未超限的结果。即使上限只有 1，`read` 也走原来的分段读逻辑。否则读存档时又生成下一份地址，可能永远读不到内容。
2. 调用 `save`，检查是否成功。把 `ok` 改为 `false` 跑一遍，上限 36 也要返回 `inline`。虚构一条“已保存”的回执会让后面所有动作读错地方。
3. 单独计算裸提示。放得下才继续。带前后换行的 `"\n\n[...]\n\n"` 是 9 个单元，算 7。带两个换行的提示是 10 个单元，也算 7。于是正文可用 `cap-14`。
4. 将余量交给第 66 章。当前简化题只有纯文本，判断头部能否达到 5 就知道要不要展示正文。多块情况要看实际保留的内容。

## 原版 DSH 如何打破循环依赖

提示中有“省略了多少字节”。你要先知道提示长度才能分配正文，却要先分配完正文才能知道准确的数字。读 [`bound`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/index.ts#L92-L107) 和 [`worstNotice`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/index.ts#L108-L120)，先假定全部都被省略，用最大的数字预留空间。保留首尾后再按真实数量调用 [`formatSpillNotice`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/notice.ts#L21-L24)。即使数字从四位降到三位也无需重新求解。

[`merged`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/index.ts#L121-L130) 只合并相邻的文本，图片依旧是一整块。再看 [`tools/post-execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/index.ts#L134-L151)，注意处理发生在工具输出被接受之后。[Go 入口](../go/cmd/dsh/sdk_spill.go) 先处理搜索工具自己的页长，再套 [Bound 和 Preview](../go/internal/spill/retain.go)。[TypeScript 对照](../ts/spill-policy.ts) 也保留这两个决策点。这里的额度管的是工具内容估算，不能替代进程输出硬上限或整个模型请求的预算。

## 进阶实作　预留说明再计算

```sh
go run ./cmd/learn -deep 67
go test -overlay=./_deep67/overlay.json -v ./internal/spill -run '^TestDeep67'
```

[进阶测试](../go/internal/spill/deep67_test.go)

把假提示换成真实格式，固定路径 `archive/full.txt`，正文为 512 份 `X中😀`。试试直接拼上一个省略号，卡在上限正好等于 39 的用例会失败。正确结果只有提示。再把预算改成 128，正文分到 81，最终省略 **3512 字节**。这时对照 `4096 - len(left) - len(right)`。两个片段按 UTF-16 额度挑选，最后按 UTF-8 报账。换成带图片的用例，提示还会单列省略的图片张数。

[66 只给十个 token，怎么同时看清开头和结尾](66-ends.md) ← [全书目录](README.md) → [68 搜索结果存好以后，重启还能接着读吗](68-reopen.md)
