# 359 监听一个还没有创建的配置文件

前几章靠手动刷新。现在要盯住一份配置补丁，用户还没写过它，连放补丁的目录也没有。直接要求整个文件做真实路径解析，第一次启动就会失败。先解决在哪里等，下一章才处理通知到达后做什么。

在 `go` 目录运行

```sh
go run ./cmd/learn 359
go test -v ./_work -run '^Test359'
```

在 `_work/359_watchroot.go` 补全 `WatchTarget`。先读[用例](../go/learn/359_watchroot_test.go)，再对照[参考实现](../go/learn/359_watchroot.go)。

## 每退一层就保留一个名字

练习用一张虚拟目录表。`/alias` 指向 `/shop`，`/file` 已经存在但它是普通文件。要监听 `/alias/new/patch`，先从它的父路径开始。

1. 找不到 `/alias/new`。把 `new` 留在待拼接的部分里，向上退到 `/alias`。
2. 确认它是目录，解析为 `/shop`。把刚才保存的 `new/patch` 接回来。
3. 用 `/shop/new/patch` 再登记一次。两条路径应产生同一个键。否则一次保存可能触发两次独立刷新。

如果起点改成 `/file/new/patch`，发现 `/file` 是普通文件时就要失败。继续向上寻找会让调用者误以为已经监听成功。

原版 DSH 在 [`findWatchRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/watch-config.ts#L9-L24) 中只把不存在视为可以向上找的情况。[`canonicalRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/watch-config.ts#L12-L22) 将已经存在的部分规范化，并保留剩余路径与监听深度。宿主层的 [`configPaths`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L289-L304) 会记录原始和规范两种路径，释放时一起移除。

## 进阶实作　解开父目录的别名

```sh
go run ./cmd/learn -deep 359
go test -overlay=./_deep359/overlay.json -v ./internal/hmr -run '^TestDeep359'
```

在 `_deep359/watch.go` 重建 [`CanonicalConfig`](../go/internal/hmr/watch.go)，用[进阶测试](../go/internal/hmr/deep359_test.go)检查。

## 从虚拟树过渡到真实路径

Go 改用 `filepath.Abs`、`os.Stat`、`filepath.EvalSymlinks` 和 `filepath.Rel`。先在临时目录下只给出尚未创建的两层目录，再用普通文件堵住父路径。前者返回规范目标，后者返回错误。

[TS 入口](../ts/hmr.ts)的 `canonicalConfig` 同样只解析已存在的父目录。课程实现对登记目标轮询文件身份，原版在已存在的目录上建立监听并过滤子路径。这里验证的是缺失目录和路径别名的结果。文件在两次轮询之间出现又立即消失时，课堂监听器可能看不到这个瞬时事件。

[358 加载时文件又被保存了一次](358-keepsample.md) ← [全书目录](README.md) → [360 连按三次保存会启动几次刷新](360-onechange.md)
