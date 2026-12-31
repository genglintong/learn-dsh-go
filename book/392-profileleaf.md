# 392 把配置名限制在一层目录内

上一章已经选定模式，现在需要找到目录。`shop`、`shop.v2` 和 `shop/../other` 都是字符串。若先调用 `filepath.Join` 再看最终路径，第三个名字里的目录切换痕迹会消失，程序可能把修改落到另一家店。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 392
go test -v ./_work -run '^Test392'
```

打开 `_work/392_profileleaf.go`，补全 `ProfileLeaf`。先读[测试输入和预期](../go/learn/392_profileleaf_test.go)，再核对[参考实现](../go/learn/392_profileleaf.go)。

## 把字符串当作名字验证

`profile` 在这里指一份可独立装配的应用配置。它的文件放在配置根目录下的 `profiles/<name>/`。合法名称、目录存在、允许创建，是三个独立的问题。

1. 先判断空串、当前目录和父目录。拒绝大小写混写的 `desktop` 和 `node_modules`，前者归桌面宿主，后者影响依赖查找。
2. 在任何路径清理前检查正反斜线。`strings.ContainsAny` 只要遇到集合中的任一字符就返回真。保留 `shop.v2`，点可以出现在普通名称中。
3. 用 `strings.ContainsFunc` 检查控制字符。把换行留给日志格式本身，避免一个名字伪造两条输出。

| 输入 | 名称通过 | 后续动作 |
| --- | --- | --- |
| `headless` | 是 | 缺少清单时可由内置模板创建 |
| `shop` | 是 | 查已有清单，或显式指定模板 |
| `a/../shop` | 否 | 不创建任何目录 |

## 用反例检查实现

先写一个只取 `filepath.Base` 的版本，把 `../shop` 传入。它会返回看似完好的 `shop`。改为对原串做检查，非法输入的返回路径必须为空，合法中文名仍然可以使用。不要为拦截父目录而把所有带点的名称都拒掉。

## 原版 DSH 怎样处理这一步

- [`rejectElectronProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L93-L97)　将 desktop 混写大小写，确认在进入应用前就会被拦截，这个判断独立于路径是否合法。
- [`resolveProfileDir`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L194-L201)　把包含分隔符的名字与单独的点号送入函数，注意原版先验证原始名字，再将它拼到 profiles 下。
- [`initProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L834-L845)　先判断清单是否存在，缺失时只有内置模板能自动创建。合法的自定义名字也可能没有对应的配置。

原版分两处限制路径和桌面宿主。Go 还检查 `filepath.IsLocal`，TS 在 Windows 拒绝特殊文件名字符。两端都在打开时用 `Lstat` 或 `lstat` 检查配置目录和关键文件。这里的字符串检查不能证明磁盘上的目标不是链接，目录检查也不等于操作系统沙箱。

## 进阶实作　把配置名限制在一层目录内

```sh
go run ./cmd/learn -deep 392
go test -overlay=./_deep392/overlay.json -v ./internal/launcher -run '^TestDeep392'
```

编辑 `_deep392/profile.go` 中的 `profilePath`。用[进阶断言](../go/internal/launcher/deep392_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/profile.go)和 [TypeScript 的 `profilePath`](../ts/launcher-profile.ts)分别追踪同一个输入。

进阶版返回路径和错误。先用 `t.TempDir()` 作为根，检查 `shop` 恰好位于 `profiles` 的下一层，再给 `Request.Prepare` 一个不存在的自定义名称。路径合法仍会得到“配置不存在”，下章再讨论什么时候可以创建。

[391 先选定唯一的配置导出模式](391-dumpchoice.md) ← [全书目录](README.md) → [393 迁移旧模板时保留用户的装配顺序](393-bundleorder.md)
