# 45 走进子目录，应该读哪几份项目说明

你在 `/repo/ui/src` 问“这个包用什么命令测？”外层仓库写着“跑全仓测试”，内层项目写着“只测当前包”。两个目录都有 `.git`。先别让模型猜。把将要送出的文件名按顺序写在纸上。

```text
/repo/.git/                 外层标记
/repo/AGENTS.md             跑全仓测试
/repo/ui/.git               内层标记，是普通文件
/repo/ui/AGENTS.md          只测当前包
/repo/ui/src/CLAUDE.local.md  加上 -race
```

如果你只看当前目录，就丢了“只测当前包”。如果一路读到磁盘根，就把独立的外层规则也带进来。第 44 章解决了外部命令何时能追加提示，这次连外部命令也不需要。SDK 自己要决定哪些文件可以作为上下文。

## 第一步　把向上查和向下读拆开

在 `go` 目录运行，先读 [Test45](../go/learn/45_roots_test.go)，再打开 `_work/45_roots.go`。

```sh
go run ./cmd/learn 45
go test -v ./_work -run '^Test45([^0-9]|$)'
```

`InstructionDirs` 接收一个函数参数 `hasMarker`。把它当作 `os.Stat` 前面的一层薄封装。测试用一个函数记下你问过哪些路径，先把终端里的失败和下表对上。

| 次序 | 询问的路径 | 结果 | 下一步 |
| --- | --- | --- | --- |
| 1 | `/repo/ui/src/.git` | 没找到 | 继续问父目录 |
| 2 | `/repo/ui/.git` | 存在 | 立即停止 |
| 3 | 已收集 `src, ui` | 反向得到 `ui, src` | 才开始读说明 |

1. 用 `filepath.Clean` 规范起点。每轮先把目录本身放入 `upward`，再询问 `filepath.Join(dir, ".git")`。父目录由 `filepath.Dir` 计算。原版 DSH 的 [`findProjectRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/files.ts#L232-L247) 在每层遍历可配置的标记，首次命中就返回。
2. 找到就停止。如果已经到磁盘根还没找到，**退回起点本身**。如果标记检查出错，返回错误并丢弃路径。试着把错误分支改成 `continue`，想一想循环到了根会怎样。不要运行这个死循环。
3. 按 `out[len(out)-1-i] = dir` 把收集结果反过来。原版 [`ancestorChain`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/files.ts#L255-L268) 从已知项目根和当前目录重新构造同一条链。Go 练习复用刚走过的目录，运行时的 `Chain` 还会拒绝根之外的目的地。

重新跑测试。第一行日志应当先查 `src` 再查 `ui`，采用的是 `ui` 再 `src`。此时还没读过任何说明正文。[Go 参考实现](../go/learn/45_roots.go)。

## 第二步　知道目录以后，怎样选文件

标准配置给每个目录四次机会。按 [`instructionFileCandidates`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/files.ts#L356-L369) 走一遍，先 `AGENTS.md`、`CLAUDE.md`，再 `AGENTS.local.md`、`CLAUDE.local.md`。每个存在的文件都可以参加后续选择。这里的 `local` 是同一层的另一组文件名。

假设两个全局目录也各放了一份不同的 `AGENTS.md`。原版 [`userGlobalRoots`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/files.ts#L90-L101) 给出两处位置，[`discoverInstructionFiles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/files.ts#L323-L346) 先按绝对路径避免收集同一文件两次。现在这份请求的候选顺序应为

```text
$DSH_HOME/AGENTS.md
$DSH_AGENTS_HOME/AGENTS.md
AGENTS.md                 ← 相对项目根 /repo/ui
src/CLAUDE.local.md
```

打开 [Go 的 baseLocations](../go/internal/instructions/compose.go) 和 [TS 的 baseDirs](../ts/instruction-files.ts)，用手指沿着两个循环读。全局路径的展示名和磁盘路径分开存放。项目路径相对最近的根。课程只读取显式指定的两个全局位置，不向读者的默认个人目录寻找资料。原版还能按默认 home 解析。

## 进阶实作　查到最近的项目根

```sh
go run ./cmd/learn -deep 45
go test -overlay=./_deep45/overlay.json -v ./internal/instructions -run '^TestDeep45([^0-9]|$)'
```

[进阶测试](../go/internal/instructions/deep45_test.go) 同时创建外层目录标记和内层文件标记。打开 [运行时查找函数](../go/internal/instructions/files.go)，把真实 `os.Stat` 的返回分三路。没有找到只认 `errors.Is(err, os.ErrNotExist)`，遇到其他错误停止，命中则不要求 `IsDir()`。再把取消检查放到每轮查找之前。

**自己加一个反例。** 把内层标记更名为 `go.mod`。只给 `[]string{".git"}` 会退到外层，给 `[]string{"go.mod",".git"}` 会在内层停住。为什么只改变数组顺序也不可能让外层优先？因为目录是外层循环，每个目录里的标记才是内层循环。

[只读配置](../examples/instructions.patch.yml) 显式启用项目说明和手动压缩。默认课程不会擅自读取项目规则。要看真正发给模型的顺序，先用第 50 章的 `TestDeep50InstructionLifecycle`，它只读取临时项目里的合成文件。

[44 同一个孩子重新打开，旧回调还能送达吗](44-residency.md) ← [全书目录](README.md) → [46 两份说明内容一样，究竟保留哪份](46-siblings.md)
