# 214 为什么终端看不到模型用的变量

## 一条成功的请求还有另一面

第 205 章的配置能从环境读取指定值。现在模型又要求调用 Bash 计算价格。Bash 默认能继承父进程的环境。请求发对了，并不能证明负责算价格的工具没有收到额外数据。

先在阅读器里看 `LANG`、`SHOP_SLOT`、`TERM` 三个普通名字。只靠常见敏感词过滤时，它们都会留下。若宿主恰好指定 `SHOP_SLOT` 是模型用的私密来源，就需要把它从交给工具的环境副本里移除。

在 `go` 目录运行

```sh
go run ./cmd/learn 214
go test -v ./_work -run '^Test214'
```

在 `_work/214_shellnames.go` 补全 `PublicNames`。先读[用例](../go/learn/214_shellnames_test.go)，再对照[参考实现](../go/learn/214_shellnames.go)。

入门函数只负责已有过滤之后的最后一步。请保留原顺序，用 `EqualFold` 匹配大小写变体。变量值没有参加计算，课程页面也不需要展示它。

## 在本机重做失败实验

回到仓库根目录。使用已经安装的项目依赖运行

```sh
npm run build
node --test --test-name-pattern='SDK credential isolation ' tests/contract.mjs
```

[这个实验](../tests/sdk-auth.mjs)给测试进程一个合成变量，名称里没有常见敏感词。模型的回环服务只比较收到的头是否符合预期。随后启动真实 Bash，把查询值的标准输出丢弃，只报告变量是否存在。修改之前请求正确，两端的 Bash 都看见了这个名字。补充过滤后，请求仍然通过，Bash 报告隔离。这个 Bash 实验在 Windows 跳过。

## 进阶实作　过滤宿主声明的额外引用

```sh
go run ./cmd/learn -deep 214
go test -overlay=./_deep214/overlay.json -v ./internal/credentials -run '^TestDeep214'
```

在 `_deep214/credentials.go` 重建 [`PrivateName`](../go/internal/credentials/credentials.go)，用[进阶测试](../go/internal/credentials/deep214_test.go)检查。

## 原版 DSH 和课程各做了哪一步

原版 [`apiKeyEnv`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/config.ts#L50-L61) 指出要查的来源。[`SENSITIVE_ENV_PATTERN`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess/src/index.ts#L47-L54) 按常见敏感词匹配，[`scrubbedParentEnv`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess/src/index.ts#L73-L85) 还会剔除受管理的前缀并处理代理。课程在 [Go 的子进程判断](../go/cmd/dsh/sdk.go) 和 [TS 的 sdkChildEnvironment](../ts/sdk-bash-processes.ts) 另外排除宿主通过 `DSH_MODEL_KEY_REFS` 明确列出的名字。该扩展属于课程。

这一步控制父进程自动传入的变量。用户显式授权的 MCP 环境映射、工具能读取的文件、进程所在的系统隔离属于不同检查。不要把通过这一条测试解读为已经实现完整沙箱。

[213 窗口显示完成就算授权成功吗](213-authproof.md) ← [全书目录](README.md) → [215 账号服务可以把请求发给谁](215-serviceorigin.md)
