# 366 替换源码为什么要重新读包清单

上章确认价格源码需要重读。包作者还在上一级的 `package.json` 修改了入口。如果只清掉价格模块，解析器下一次仍然可能按旧清单寻找入口。现在给替换计划补上受影响的清单路径。

在 `go` 目录运行

```sh
go run ./cmd/learn 366
go test -v ./_work -run '^Test366'
```

在 `_work/366_manifestwalk.go` 补全 `NearbyManifests`。先读[用例](../go/learn/366_manifestwalk_test.go)，再对照[参考实现](../go/learn/366_manifestwalk.go)。

## 从文件所在目录向上走

假设改动文件是 `/shop/src/lib/a.mjs`。这次允许查看的根是 `/shop`，系统里还有一个邻居 `/shop2`。

| 检查目录 | 清单存在 | 动作 |
| --- | --- | --- |
| /shop/src/lib | 否 | 继续向上 |
| /shop/src | 是 | 收集内层清单 |
| /shop | 是 | 收集根清单后停止 |
| / | 是 | 已经超出范围 |

先在阅读器缩小允许范围，再把文件切换到邻居目录。简单的字符串前缀会把 `/shop2` 当作 `/shop` 的子目录。把目录分隔符也放进判断，再单独允许根本身，才能同时通过两个场景。

原版 DSH 从 [`profileRoots`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L1114-L1123) 获取配置根以及链接包的真实根。[`packageManifests`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L1126-L1134) 沿父目录收集现有清单，执行更新前才由 [`invalidate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L886-L892) 让这些清单的缓存过期。失效意味着下次解析要重新读取文件，磁盘上的清单照常保留。

## 进阶实作　约束清单查找的目录边界

```sh
go run ./cmd/learn -deep 366
go test -overlay=./_deep366/overlay.json -v ./internal/hmr -run '^TestDeep366'
```

在 `_deep366/files.go` 重建 [`PackageManifests`](../go/internal/hmr/files.go)，用[进阶测试](../go/internal/hmr/deep366_test.go)检查。

## 让相似目录都真的存在

进阶测试会建四份临时清单，根的上面一份，允许的根和内层各一份，名字相似的邻居一份。验证结果必须由近到远，并且只含中间两份。Go 用 `filepath.Rel` 考察目录关系，到文件系统根也要及时停止。

[TS 的 profileRoots 与 packageManifests](../ts/hmr.ts)提供了同样的路径推演。再跑 `go test -v ./internal/hmr -run '^TestHMRResolve$'` 检查链接目录。课程的计划会列出清单，插件管理器在刷新时重读配置。原版还会使 Node 的包清单缓存失效，这部分宿主能力和仅仅算对清单列表是两层证据。

[365 两个依赖环只有一个需要更新](365-updatecycle.md) ← [全书目录](README.md) → [367 同名包换目录为何要求重启](367-mappedmove.md)
