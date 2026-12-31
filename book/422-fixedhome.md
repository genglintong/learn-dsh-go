# 422 同一份会话为什么两种模板要改不同的行

这组实现第一次测试“插件不能随意改写会话目录”时，给单次任务写了一行 `id: sessions`。测试预期拒绝，程序却正常完成了查价。检查实际生效的树才发现，补丁连目标都没有命中。

原版有两套配置都使用 JSONL 会话持久化。JSONL 把每条记录写为单独一行。两套配置给同一实现起了不同的行名。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 422
go test -v ./_work -run '^Test422'
```

打开 `_work/422_fixedhome.go`，补全 `StoreCodec`。先读[测试输入和预期](../go/learn/422_fixedhome_test.go)，再核对[参考实现](../go/learn/422_fixedhome.go)。

## 先核对行名，再看落盘文件

| 入口 | 配置行 ID | 这次要求的编码 | 应找到的会话文件 |
| --- | --- | --- | --- |
| 单次任务 | `session-persistence-jsonl` | `none` | `session.v4.jsonl` |
| 最小 SDK | `sessions` | `zstd` | `session.v4.jsonl.zstd` |

Zstandard 是一种无损压缩格式。这里原始事件的含义相同，文件编码不同。两次实验分别使用新的临时主目录，避免把旧数据的编码检查混进来。

1. 在[基础包](../go/profiles/catalog/base.yml)和[最小 SDK 包](../go/profiles/catalog/sdk-minimal.yml)里搜索 `@deepseek-ai/dsh-session-persistence-jsonl`。读它上面的 `id`，再往下看 `root`。
2. 把两种行名作为第一个条件。第二个条件检查固定目录引用的文本，不能执行它。第三个条件只保留 `none` 或 `zstd`。
3. 交给原生模块时只传 `compression`。运行时已经知道本次的主目录，外部包没有必要提供另一个写入目的地。

下面是单次任务的输入。`!!js` 是 YAML 标签。课程检查器把它保存为带 `__jsExpr` 的数据对象，随后只匹配这一种固定写法。

```yaml
- id: session-persistence-jsonl
  config:
    root: !!js dshHomePath('sessions')
    compression: none
```

## 用反例检查实现

做三次只改一项的实验。把行名改成另一种模板的 ID，观察目标缺失。把目录引用里的 `sessions` 改成 `other`，观察拒绝交付。最后恢复目录，把编码改成 `gzip`，再次检查拒绝。

第一种失败发生在目标匹配阶段。后两种发生在已命中目标、向课程宿主交付修改的阶段。只断言进程退出码无法证明旧目录没有被动过，检查[跨进程验收](../tests/cli-bundle-boot.mjs)里的 `assertLog` 如何按会话找到实际文件。

## 原版 DSH 怎样处理这一步

- [`Config`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/index.ts#L106-L119)　原版持久化插件接收根目录和压缩选项。对照两套模板，区分行的 id 与它们共同使用的实现包。
- [`dshHomePath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/home-paths/src/index.ts#L155-L163)　沿着 dshHomePath 读到 resolveDshHome。课程只比较一个固定的目录引用，绝不解释任意输入表达式。
- [`generationLogFilename`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/format.ts#L55-L62)　定位生成日志文件名的位置。决定编码之后，再去会话目录检查物理文件名，避免只看导出配置。

原版的 `dshHomePath` 负责从主目录解析路径，持久化后端接收 `root` 和 `compression`，文件名由 `generationLogFilename` 生成。课程实现不执行输入表达式，`sessionCodec` 只接受精确的固定引用及两个字段。`nativeEdit` 把它转换为课程存储模块认识的修改。

这条限制用于新接通的**包层**。读者主动给 SDK 提供的路径配置另有原来的解析和目录检查。把一个入口上的规则挪到另一个入口之前，应先读它已有的契约。

## 进阶实作　同一份会话为什么两种模板要改不同的行

```sh
go run ./cmd/learn -deep 422
go test -overlay=./_deep422/overlay.json -v ./internal/launcher -run '^TestDeep422'
```

编辑 `_deep422/runtime.go` 中的 `sessionCodec`。检查[进阶断言](../go/internal/launcher/deep422_test.go)，再对照 [Go 运行时](../go/internal/launcher/runtime.go)和 [TypeScript 的 `sessionCodec`](../ts/launcher-runtime.ts)。

进阶断言把合法引用改成一个含有多余字段的对象。若只看 `__jsExpr` 的文本，就会错误接纳它。试着分别去掉内层对象检查和外层字段数检查，各找一个会失败的断言。

[421 为什么不能把外部补丁统一放到最后](421-slotdelta.md) ← [全书目录](README.md) → [423 改了文件工具的配置，为什么还是不能用](423-flagrow.md)
