# 318 本地有源码为什么仍然找不到官方包

前面的更新入口拒绝了受保护的官方包。那从 DSH 源码目录启动时，官方包到底该去哪找？有两种常见情况。用户装的是发行版，需要与宿主版本搭配的包。贡献者正在开发一棵源码树，需要调试刚刚编译出来的本地代码。

在 `go` 目录运行

```sh
go run ./cmd/learn 318
go test -v ./_work -run '^Test318'
```

在 `_work/318_officialtarget.go` 补全 `BundleLocation`。先读[用例](../go/learn/318_officialtarget_test.go)，再对照[参考实现](../go/learn/318_officialtarget.go)。

## 先做一张选择表

| 当前环境 | 同名候选 | 已有入口 | 补丁齐全 | 结果 |
| --- | --- | --- | --- | --- |
| 发行版 | 0 | 否 | 否 | 选定对应的发行包 |
| 源码树 | 1 | 是 | 是 | 链接到本地包 |
| 源码树 | 1 | 是 | 否 | 停止 |
| 源码树 | 2 | 是 | 是 | 停止 |

从第一行开始写，别急着把“候选数不等于一”放在函数开头。发行版根本不需要本地源码。后两行同样重要，找不到本地补丁如果悄悄去外面安装，会让开发者误以为正在运行刚刚修改的代码。

## 进阶实作　从命令行安装位置核对官方包

```sh
go run ./cmd/learn -deep 318
go test -overlay=./_deep318/overlay.json -v ./internal/plugin -run '^TestDeep318'
```

在 `_deep318/versions.go` 重建 [`OfficialTarget`](../go/internal/plugin/versions.go)，用[进阶测试](../go/internal/plugin/deep318_test.go)检查。

进阶用例用临时目录建立一棵小型源码树。先放普通 CLI 清单，得到 `shop@2.0.0`。再把它换成有工作区依赖的原版 CLI，补上根清单和包声明。落下 `main.js` 以后仍然缺 `active.yml`，此时保持失败。补上这个文件，得到指向临时目录中目标包的 `link:` 声明。最后再造一个同名包，结果应重新回到失败。

## 原版 DSH 用什么证据识别本地包

[`officialBundleInstallTarget`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/official-install-target.ts#L24-L30) 从真实安装锚点读取 CLI 的依赖信息。[`matches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/official-install-target.ts#L31-L42) 检查源码树结构及候选数，[`bundlePatchPaths`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/official-install-target.ts#L45-L57) 沿着声明找到全部补丁，并逐个确认文件存在。对照[课程 TS](../ts/plugin-versions.ts)和 Go 的 `localFile`，课程额外检查解析符号链接后的目标还在允许目录内。整个实验只返回安装目标，没有执行本地包里的任何代码。

[317 列出更新之前先证明旧版能装回去](317-updateorigin.md) ← [全书目录](README.md) → [319 构建被阻止时哪些名字可以交给人决定](319-blockedbuild.md)
