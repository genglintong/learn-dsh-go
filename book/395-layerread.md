# 395 可选补丁缺席和读取失败有何区别

把一份补丁移开，命令仍然能导出默认价格。再放回同名文件，换成无法解析的内容，命令却应该失败。两次都没得到可用配置，为什么不能都跳过？

一个是用户没有选择覆盖，另一个是用户已经表达了意图，程序没能读懂。把这两种状态折叠，会让系统拿错误价格继续运行。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 395
go test -v ./_work -run '^Test395'
```

打开 `_work/395_layerread.go`，补全 `ReadLayerFile`。先读[测试输入和预期](../go/learn/395_layerread_test.go)，再核对[参考实现](../go/learn/395_layerread.go)。

## 给“存在”单独留一个返回值

练习使用标准库 `fs.FS` 接口。它代表可以按名字读取的文件系统。测试里的 `fstest.MapFS` 只在内存里放几项文件，便于精确制造错误。

| 输入 | present | err | 后续动作 |
| --- | --- | --- | --- |
| 缺少可选层 | false | nil | 继续读下一层 |
| 缺少显式层 | false | 非空 | 停止此次导出 |
| 文件是零字节 | true | nil | 进入语法校验，不能当作空数组 |
| 文本为 `[]` | true | nil | 合法的零条补丁 |
| 非法 UTF-8 | false | 非空 | 停止，不能猜测内容 |

1. 用 `fs.ReadFile` 读数据。只在 `optional` 且 `errors.Is(err, fs.ErrNotExist)` 时跳过。`errors.Is` 能看穿附带路径信息的包装错误。
2. 其他错误直接交回调用者。对成功读出的内容检查 UTF-8 编码。
3. 正常返回 `data, true, nil`，把是否符合 YAML 数组的判断留给下一层。

## 用反例检查实现

故意在 `len(data)==0` 时跳过。测试会让你看到一个真实存在的空文件被抹掉。修复后查看进阶测试，超出 4 MiB、目录和符号链接即使标成可选也不能静默回退。

## 原版 DSH 怎样处理这一步

- [`loadOptionalPatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L535-L544)　跟踪可选全局层的 ENOENT 分支，再用权限问题代替缺文件，观察其他读取错误为什么仍然失败。
- [`loadOverlayPatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L555-L563)　从同一次读取动作比较命令行文件和可选层，调用方明确要求的覆盖缺席时不能继续用默认价格。
- [`parsePatchList`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L590-L611)　文本可读只是第一关。原版接着检查顶层数组及每一项的映射类型，空文件与空数组因此不同。

原版用 `ENOENT` 区分可选缺席，强制文件则直接报告失败。课程增加了输入上限、最终文件类型、打开前后文件身份和编码检查。Go 使用 `os.SameFile` 与有界读取，TS 比较设备号和文件号。课程对外给固定错误说明，避免解析器把原始内容加入日志。

## 进阶实作　可选补丁缺席和读取失败有何区别

```sh
go run ./cmd/learn -deep 395
go test -overlay=./_deep395/overlay.json -v ./internal/launcher -run '^TestDeep395'
```

编辑 `_deep395/layers.go` 中的 `readFile`。用[进阶断言](../go/internal/launcher/deep395_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/layers.go)和 [TypeScript 的 `readLayerFile`](../ts/launcher-profile.ts)分别追踪同一个输入。

在[隔离实验](../docs/labs/launcher.md)里把店铺补丁改成未闭合的序列。普通导出失败后只运行默认导出，再读回那份坏文件。预期能看到包层，而错误文件保持原样。解释一下为什么“捕获所有错误再回退”无法提供相同的诊断能力。

[394 目录替换失败后谁能恢复旧版本](394-swapback.md) ← [全书目录](README.md) → [396 跟踪一件商品在四层配置中的价格](396-layerstack.md)
