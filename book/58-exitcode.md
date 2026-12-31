# 58 没搜到、搜失败和结果不完整怎么分

如果你刚给 `grep` 套了一个 Go 函数，很可能写过这样的判断。

```go
if err := cmd.Run(); err != nil {
    return err
}
```

用它搜 `func Total`，有定义就正常。把函数名换成不存在的 `func Tax`，工具却报告调用失败。模型接下来可能会重试一个本来已经完成的查询。

在 `go` 目录运行，先读 [Test58](../go/learn/58_exitcode_test.go)，再打开 `_work/58_exitcode.go`。

```sh
go run ./cmd/learn 58
go test -v ./_work -run '^Test58'
```

解开 `InspectExit`。输入是进程结束时已经收集到的事实。先看 `Exit=1` 和 `Exit=2` 两条记录，为什么不能一起丢进 `err != nil` 的分支？

## 第一步　翻译退出码

Go 的 `exec.Cmd` 关心进程是否以 0 退出。上层工具还要解释具体程序的约定。原版 DSH 的 [`outcome.exitCode`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/search-core.ts#L248-L260) 把 0 和 1 都列入正常结束的范围。

| 进程给出的证据 | 工具应该交付什么 | 模型下一步可以做什么 |
| --- | --- | --- |
| 0，输出完整 | 继续解析 | 按候选行读文件 |
| 1，输出完整 | 成功，空结果 | 换关键词或放宽范围 |
| 2，正则被拒 | `SEARCH_INVALID_PATTERN` | 改表达式 |
| 2，目录不存在 | `SEARCH_FAILED` | 检查路径 |
| 超过工具期限 | `SEARCH_ABORTED` | 缩小检索范围 |
| 0 或 1，曾经丢过字节 | `SEARCH_RAW_OUTPUT_OVERFLOW` | 缩小范围，重新取得可信结果 |

表里的“空”也有前提。一个目录只有隐藏文件，默认内容检索可能连可搜索文件都没有，这时真实 `rg` 可能退出 2。放一个可搜索且不命中的普通文件进去，下一次才得到 1。[三端测试](../tests/sdk-search.mjs) 用同一目录做了这两次操作。

## 第二步　决定谁有权解释错误

在 [Go 参考实现](../go/learn/58_exitcode.go) 里按下面的顺序恢复分支，每加一层就重跑测试。

1. **先检查是否中止。** 计时器触发后，子进程可能因信号结束。若只读最后的退出码，会丢掉是谁先要求它停下。运行时还把上层主动中断交回通用工具取消流程。
2. **再看异常退出。** 原版 [`classifyRunFailure`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/search-core.ts#L125-L131) 只在保留的错误片段中识别两类模式错误。比如 stderr 只剩末尾八字节 `abcdefgh`，就没有证据断定开头曾有正则错误。别凭猜测补回去。
3. **再看完整性。** 原版 [`completeStdout`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/search-core.ts#L140-L156) 在返回“无命中”前也检查丢失标记。把 `Lost` 和 `Exit == 1` 调换，运行 `Test58`，观察哪一个故障注入用例会被误称为空。
4. **最后决定是否解析。** 这里还没有读 JSON，`parse` 只意味着允许下一章开始工作。

## 第三步　为什么还要读已经装不下的东西

原版 [`runRipgrep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/search-core.ts#L194-L221) 给 stdout 和 stderr 两条独立管道。Go 在 [execute](../go/internal/search/process.go) 里给 `cmd.Stdout` 和 `cmd.Stderr` 两个不同的 `io.Writer`。前者用来解码，后者给人判断错误。默认保留量分别为 20,000,000 字节和 65,536 字节。

假设只允许保留五字节，用手模拟 `Write`。

| 本次送来的块 | 保留开头的记录器 | 保留末尾的记录器 | 本次应返回 n | 是否丢过 |
| --- | --- | --- | --- | --- |
| `a` | `a` | `a` | 1 | 否 |
| `bcde` | `abcde` | `abcde` | 4 | 否 |
| `fg` | `abcde` | `cdefg` | 2 | 是 |
| `hijklmn` | `abcde` | `jklmn` | 7 | 是 |

如果最后一次只返回 5，复制循环会遇到短写。停读还可能让另一端卡在写管道。记录器要消费整块，只保留预算允许的部分，并把已经丢失这个事实一直留到最后。这样搜索进程能退出，调用者也不会把残页当成完整数据。TS 在 [runSearch](../ts/search-run.ts) 中监听两个输出流并等 `close`，区别于刚收到进程 `exit` 的时刻。

## 进阶实作　写满后继续接收

```sh
go run ./cmd/learn -deep 58
go test -overlay=./_deep58/overlay.json -v ./internal/search -run '^TestDeep58'
```

[进阶测试](../go/internal/search/deep58_test.go) 在临时覆盖文件 `_deep58/process.go` 中只挖掉 `Write`。先保存原长度 `n`，再算 `n - (limit - len(data))`。若大于零，前缀可以截短本次输入。尾部若整块已超限，直接取最后五字节，否则从旧数据头部移走恰好多出的数量。最后统一追加并返回原长度。

再做一个实验。把第四行换成只送一字节，同时给 stdout 和 stderr 都送一次。前缀不动，尾部滑动一位，两边的 `lossy` 都不能恢复为假。下一章要靠它保证解码器拿到完整的记录流。

**边界**　这里练习分类的是搜索执行器内部的结果。原版、Go 和 TS 都由装配的超时策略执行工具预算。策略的计时器先响时，模型最终看到 `TOOL_TIMEOUT`。没有装入策略时，这个声明不会主动打断搜索。见[第 87 章](87-toolclock.md)的三方复跑。

[57 一个搜索条件怎样变成独立参数](57-argv.md) ← [全书目录](README.md) → [59 一行 JSON 什么时候才算一次命中](59-record.md)
