# 245 同一张图片换账号后还能复用吗

用户发来同一张价签两次。上一次文件服务已经给了一个远端编号，直接复用可以少传一次图片。现在只换一个条件，第一次用 API Key，第二次改用账号登录。两次图片字节完全相同，原来的文件编号却未必属于当前请求。

在 `go` 目录运行

```sh
go run ./cmd/learn 245
go test -v ./_work -run '^Test245'
```

在 `_work/245_fileowner.go` 补全 `ShareUpload`。先读[用例](../go/learn/245_fileowner_test.go)，再对照[参考实现](../go/learn/245_fileowner.go)。

## 先画两层键

第一层定位服务与授权范围。第二层在这个范围内寻找图像版本。给照片缩小尺寸后，附件仍然是同一份原图，送到模型的字节却不同。这也是为什么只比较文件名、原图编号或显示大小都不够。

基础题用可比较的 Go 结构体表达四项事实。只判断 `Variant`，会错误通过换路线、换部署和重新登录的输入。再检查全部字段，保留双方都是零值时不能复用的边界。这里的代次是模拟授权身份的整数，不要把实际凭据放进断言输出。

## 进阶实作　划清远端文件的复用范围

```sh
go run ./cmd/learn -deep 245
go test -overlay=./_deep245/overlay.json -v ./harness -run '^TestDeep245'
```

在 `_deep245/messages_upload_index.go` 重建 [`uploadIndexFor`](../go/harness/messages_upload_index.go)，用[进阶测试](../go/harness/deep245_test.go)检查。

进阶代码要兼容既有 API Key 文件索引。它把认证头名称和值一并放进摘要输入，索引文件只记录作用域。换头名时，仍是同一个索引文件，却会查到不同的一组记录。读 [TypeScript 索引](../ts/deepseek-upload-index.ts) 和 [文件请求](../ts/deepseek-files.ts)，核对实际发出的头和计算范围用的头一致。旧索引缺少认证方式时，只有已有的 API Key 路线允许迁移。

## 原版 DSH 怎样验证复用有效

[`fileScope`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/file-store.ts#L75-L77) 取本次服务地址和认证头，[`deepSeekFileScope`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/upload-index.ts#L44-L46) 生成作用域，[`request`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L96-L127) 把同一份授权交给文件解析与消息推理。[三端实验](../tests/sdk-account-provider.mjs) 每次发送两处相同图片，正常时两次推理只出现一次上传。模拟文件服务返回 404 时，两处引用都改成内联图片。原版实验给附件读取提供一张固定小图，覆盖上传、复用与回退，图片归一化的独立实验见第 29 阶段。

[244 选择器应该拿到哪些字段](244-modelpicker.md) ← [全书目录](README.md) → [246 同一段工具增删历史怎样发给不同模型](246-toolroute.md)
