# 357 时间戳没变为什么还要换插件

开关一直为真，配置文本也没有变化，库存实现却从返回旧价改成了返回新价。上一章的行比较发现不了这件事。把原来的文件换成另一个同长度、同修改时间的文件。只存一个时间戳的观察者会告诉你什么？

在 `go` 目录运行

```sh
go run ./cmd/learn 357
go test -v ./_work -run '^Test357'
```

在 `_work/357_filemark.go` 补全 `ModuleStale`。先读[用例](../go/learn/357_filemark_test.go)，再对照[参考实现](../go/learn/357_filemark.go)。

## 保持两项不变，只换一项

在阅读器对照 `41/8/3000` 与 `42/8/3000`。这三个量分别指文件编号、长度和修改时间。编辑器可以先保存到一个临时文件，最后一步把临时文件改到正式名字。名字没变，底下那份文件却已经换掉了。

1. 文件消失时，先把它列为需要核对。这里没有决定停掉哪个插件。
2. 如果已经有记录，把刚才读到的文件身份跟记录比较。身份没变就可以沿用，哪怕修改时间离现在很近。
3. 如果没有基线，先问文件是否可能在采样附近才写好。把采样时间定在 5000 毫秒，分别改成 2999 与 3000，观察哪一个被选中。

原版 DSH 的 [`identityOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/module-files.ts#L20-L29) 读取三个量，[`compare`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/module-files.ts#L72-L85) 还保留了本次见到的身份。[`TIMESTAMP_RESOLUTION_MS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/module-files.ts#L6-L15) 允许较粗的时间精度。把这里的两秒写成等待两秒，会拖慢每次刷新，也没有解决文件被替换的问题。

## 进阶实作　给有记录和无记录的文件分别判定

```sh
go run ./cmd/learn -deep 357
go test -overlay=./_deep357/overlay.json -v ./internal/hmr -run '^TestDeep357'
```

在 `_deep357/files.go` 重建 [`Compare`](../go/internal/hmr/files.go)，用[进阶测试](../go/internal/hmr/deep357_test.go)检查。

## 让操作系统真的换一次文件

进阶测试先使用 `Chtimes` 让时间完全一致，再用 `Rename` 覆盖。同一文件名出现两遍，结果中也只保留一次。Go 用 `os.SameFile` 判断同一份文件，再比较长度和修改时刻。[TS 文件记录](../ts/hmr.ts)跟随原版取编号、长度和毫秒时间。

试着删掉 `SameFile` 这一项。测试会在同尺寸替换处报错。再把旧记录的写入挪进 `Compare`，连续比较两次，想一想第一轮如果没能切换，第二轮凭什么认为它已经应用？下一章专门拆这个提交时机。

三元组也有边界。同一份文件原地改写，长度和时间又被恢复时，单靠这些元数据无法辨认内容。这里做的是重载提示，不能用它校验内容完整性。

[356 停用库存后下一次调用还能找到它吗](356-stocklive.md) ← [全书目录](README.md) → [358 加载时文件又被保存了一次](358-keepsample.md)
