# 312 镜像路径末尾的斜杠为什么重要

前面解决了“装的是什么”。接着看“去哪里问”。两个人分别填写了 `https://BOX.example.org/store` 和 `https://box.example.org/store/`。按原字符串去重，同一个镜像会被查询两次。直接把路径全部删掉，更糟，同一主机上的两个仓库会被合并。

在 `go` 目录运行

```sh
go run ./cmd/learn 312
go test -v ./_work -run '^Test312'
```

在 `_work/312_registryurl.go` 补全 `RegistryBase`。先读[用例](../go/learn/312_registryurl_test.go)，再对照[参考实现](../go/learn/312_registryurl.go)。

## 一次相对地址实验

先想象把 `stock` 解析成相对路径。把基准地址当作一个文件时，最后的 `store` 会被替换掉，结果只剩 `/stock`。把它当作目录时，地址变成 `/store/stock`。软件源可以部署在主站的子目录里，这个差别会导致看似神秘的“找不到包”。

按下面的顺序补函数。

1. 调用 `url.Parse`。解析成功还不够，`relative` 也能被解析，但它没有明确的主机。缺主机就退出。
2. 只接收 HTTP 和 HTTPS。基础题同时检查用户信息、查询和片段。失败时返回空串，调用者不能继续使用原始值。
3. 只有主机名适合在这里统一大小写，路径原样保留，末尾缺一条斜杠才补上。第二次规范同一个地址，输出应该逐字相同。

## 进阶实作　保留路径并收紧地址边界

```sh
go run ./cmd/learn -deep 312
go test -overlay=./_deep312/overlay.json -v ./internal/plugin -run '^TestDeep312'
```

在 `_deep312/source.go` 重建 [`NormalizeRegistry`](../go/internal/plugin/source.go)，用[进阶测试](../go/internal/plugin/deep312_test.go)检查。

在进阶题里把 `:443` 放回 HTTPS 主机。默认端口省略和显式指定的含义相同，用 `hostKey` 统一。再传一个带查询的演示地址，期望返回 `ErrRegistry`，错误中没有原地址。

## 原版 DSH 的入口和课程的边界

[`normalizeRegistry`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L28-L32) 交给 JavaScript 的 URL 解析器，随后通过 [`protocol`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L30-L34) 检查协议，修改 [`pathname`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L35-L37) 后返回完整地址。[课程 TS](../ts/plugin-spec.ts)沿用 URL 对象，Go 通过结构化字段处理常见 HTTP 地址。课程两端对身份、查询和片段额外收紧。两门语言的网址解析器还有不同的边界，例如特殊转义字符，不能由这几个正常样例推断所有网址都相同。

[311 重装时怎样找回原来的本地依赖](311-plugindep.md) ← [全书目录](README.md) → [313 私有软件源出错能自动换镜像吗](313-registryplan.md)
