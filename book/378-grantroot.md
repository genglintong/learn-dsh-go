# 378 允许写入隔壁目录也要守住边界

项目在 `/shop`，额外允许 `/docs`。票据要写到 `../docs/order.txt`，不能因为路径里有父级就一概拒绝，更不能顺带允许 `/docs-old`。

在 `go` 目录运行

```sh
go run ./cmd/learn 378
go test -v ./_work -run '^Test378'
```

在 `_work/378_grantroot.go` 补全 `GrantedFile`。先读[用例](../go/learn/378_grantroot_test.go)，再对照[参考实现](../go/learn/378_grantroot.go)。

## 动手跟一次状态变化

1. **预先说明唯一授权**。找到 `if !path.IsAbs(cwd)`。练习假设工作目录与额外目录真实存在。实际授权前还需要检查是否物理目录。
2. **不允许绕过一个具名祖先**。找到 `if part == ".." && named`。只有开头的父级可以用于选择相邻授权目录。有名字的组件可能是链接，不能先把它抵消掉。
3. **在目录边界处匹配**。找到 `strings.HasPrefix(absolute`。比较完整目录段。相似前缀的另一间仓库没有被授权，不能被第一个根顺带接纳。

## 原版 DSH 在哪里做这件事

- [`additionalRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox/src/roots.ts#L36-L49) 逐个解析显式目录，拒绝缺失路径、非目录与通过符号链接指定的授权。
- [`writableRoots`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox/src/roots.ts#L103-L106) 只有工作区写入模式构建允许写入的目录集合，原版还会加入平台临时目录。
- [`checkedTarget`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-sandbox/src/index.ts#L177-L198) 真正修改前再次解析当前路径，检查它是否仍落在策略允许的范围内。

## 进阶实作　找出能够实际打开的授权目录

```sh
go run ./cmd/learn -deep 378
go test -overlay=./_deep378/overlay.json -v ./internal/project -run '^TestDeep378'
```

在 `_deep378/tools.go` 重建 [`selectRoot`](../go/internal/project/tools.go)，用[进阶测试](../go/internal/project/deep378_test.go)检查。

在[三端用例](../tests/cli-headless.mjs)里查看 `checks grant`。若把未授权对照放进原版默认可写的临时目录，失败用例也能写成功。测试将对照移出该范围。课程默认只开放工作区和明确授予的物理根，Go 还通过 `os.OpenRoot` 核对实际打开的目录，TS 在操作前复查路径。

对照 [TypeScript 的 `projectGrant`](../ts/project-disk.ts) 和 Go 的 `selectRoot`，检查物理目录、相似前缀、父级跳转和链接。

[377 目录没变为什么模型还会再收到提醒](377-freshcontext.md) ← [全书目录](README.md) → [379 同一个会话号为什么换目录就不能继续](379-adopt.md)
