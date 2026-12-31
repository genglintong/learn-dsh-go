# 206 查到一个值就可以发给模型吗

## 先有名字，再查值

把输入限定成刚才的模型引用名。查询它可能得到三种结果。

| 查询结果 | 解析结果 | 下一步 |
| --- | --- | --- |
| 没找到 | 没有候选值 | 查看授权顺序里还有没有下一项 |
| 只读到空格 | 找到了不合法的值 | 停止并报告配置问题 |
| 两边带空格，内部是可见字符 | 去掉外部空白后可用 | 只在允许的请求头中使用 |

不要把含有真实值的字符串拿来练习。这里所有判断都能用 `price`、`p rice`、中文和纯空格复现。

在 `go` 目录运行

```sh
go run ./cmd/learn 206
go test -v ./_work -run '^Test206'
```

在 `_work/206_wirevalue.go` 补全 `HeaderReady`。先读[用例](../go/learn/206_wirevalue_test.go)，再对照[参考实现](../go/learn/206_wirevalue.go)。

先把去空白的语句注释掉，观察首尾空格的用例失败。恢复这一行，再把循环写成只排除换行。中文和内部空格的用例还会失败。原版检查的是从感叹号到波浪号这个闭区间。Go 中可以逐字节检查，任何超出 ASCII 的字节都会被拒绝。

## 跨语言会在哪里分歧

Go 的常用 `TrimSpace` 与 JavaScript 的 `trim` 认可的空白集合略有差别。比如外围的字节顺序标记会被后者去掉。进阶测试还放入了 U+0085。先比较两个标准库的结果，随后在 Go 侧收紧这两处差异。

## 进阶实作　在组装请求头前检查值

```sh
go run ./cmd/learn -deep 206
go test -overlay=./_deep206/overlay.json -v ./internal/credentials -run '^TestDeep206'
```

在 `_deep206/credentials.go` 重建 [`Normalize`](../go/internal/credentials/credentials.go)，用[进阶测试](../go/internal/credentials/deep206_test.go)检查。

## 原版 DSH 的调用顺序

[`resolveCredentialRef`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials/src/index.ts#L168-L173) 先查是否装有凭据服务。装有服务时，它返回的缺失结果会被保留。[`normalizeApiKey`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials/src/api-key.ts#L37-L42) 先去外部空白，再分别识别空值和不合法字符。[`resolveAuth`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/index.ts#L47-L61) 为 Messages 选择 `x-api-key` 头，并将当前部署与引用一起交给授权组件。

课程在 [Go 的模型入口](../go/cmd/dsh/sdk_images.go) 读取指定的引用，供这次模型调用与文件上传使用。[TS 的 modelAccess](../ts/credentials.ts) 同样从当前进程环境取得候选。越权的引用在启动时被拒绝。合法引用缺少值或候选格式不合格时，会话仍能打开。到[第 252 章](252-absentkey.md)再检查推理尝试记录的两种错误。原版还可经本机凭据服务和请求期解析，课程没有启用真实凭据文件。

[205 一笔请求里为什么有两种名字](205-slotname.md) ← [全书目录](README.md) → [207 两条授权路线该先尝试谁](207-payorder.md)
