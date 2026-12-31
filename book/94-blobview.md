# 94 读到二进制资源后，模型会看到什么

模型现在能查价。它还需要一份商品说明。服务既能给出文字，也可能给出图片、音频或其他二进制内容。把原始对象整个转成字符串会怎样？先用 16 个字符的小输入，看清数据在哪一层被替换。

## 第一步　用两次查询拿到一个 URI

从仓库根目录运行

```sh
npm run build
node --test --test-name-pattern='SDK mcp Go (collects resource|an unadvertised|projects resource)' tests/contract.mjs
```

`list_mcp_resources` 传入 `server=shop`，得到 `shop://items/pencil`。`list_mcp_resource_templates` 给出 `shop://items/{name}`，可以用具体名称展开。`read_mcp_resource` 携带服务名和完整 URI，让该服务解释这条地址。宿主没有把它转换成本机路径。

[示例服务](../examples/mcp-server.mjs)为铅笔返回两块内容。第一块含 `text=price=7`。第二块是 10 个字节的示例二进制，编码成 Base64 后占 16 个字符。模型看到的提示说的是编码字符数，不能拿它当文件字节数。

在 `go` 目录运行

```sh
go run ./cmd/learn 94
go test -v ./_work -run '^Test94'
```

在 `_work/94_blobview.go` 补全 `ResourceView`。先读[用例](../go/learn/94_blobview_test.go)，再对照[参考实现](../go/learn/94_blobview.go)。

## 第二步　不要在输入上直接涂改

先只在最外层删除 `blob`，再打开阅读器的“嵌套字段”。数据藏在 `contents[0].extra.blob` 里，最外层根本没有那个键。修复需要覆盖对象和数组两种容器。普通字符串原样保留，遇到键名恰好为 `blob` 且值是字符串，才换成长度说明。

再试着直接修改原对象。模型的断言会通过，调用程序取回原数据的断言会失败。给两个消费者分开准备结果，程序仍然可以拿到原始对象，展示文本只包含摘要。当前课程 SDK 只把投影送入会话，还没有把完整二进制对象交给通用脚本执行器。

## 第三步　对照原版 DSH 的两个出口

[`read_mcp_resource`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-resources/src/tools.ts#L55-L65) 注册输入，[`readResource`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/connection.ts#L519-L532) 按服务转发。[`renderResourceResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-resources/src/render.ts#L16-L24) 在序列化过程中递归检查字段，最后在正文前加上服务名。工具返回的内容块则走 [`projectContent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L675-L710)。其中资源链接、音频和嵌入资源有各自的显示方式，不能指望资源列表的回调替工具结果做这件事。

[Go 结果投影](../go/internal/mcp/render.go)和 [TS 结果投影](../ts/mcp-results.ts)都用同一批固定数据验证。打开“普通字段”，你会看到形似 Base64 的商品标签被保留。这个规则只覆盖约定的二进制字段，普通正文里若含敏感内容，仍需服务在提供数据前控制访问。

## 进阶实作　让嵌套资源通过同一个展示边界

```sh
go run ./cmd/learn -deep 94
go test -overlay=./_deep94/overlay.json -v ./internal/mcp -run '^TestDeep94'
```

在 `_deep94/render.go` 重建 [`Render`](../go/internal/mcp/render.go)，用[进阶测试](../go/internal/mcp/deep94_test.go)检查。

检查三个位置。先看源对象保留了什么，再看 `tool/result` 的文本，最后看下一次模型请求中的 `tool_result`。让测试中的嵌套字段改成 `other.blob`，输出仍应只包含长度，原对象保持原值。

[93 加载成功了，为什么这一批还不能用](93-mcpload.md) ← [全书目录](README.md) → [95 文字说成功，结构化结果能入账吗](95-mcpschema.md)
