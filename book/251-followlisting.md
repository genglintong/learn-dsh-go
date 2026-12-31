# 251 改了一个端口还会刷新吗

商店助手的模型地址有时带 `/anthropic`，有时带代理前缀。一位同事改了前缀，模型菜单仍在刷新。另一位只把端口改成 9443，刷新却停了。把两个地址都交给字符串前缀判断，能解释这个现象吗？

在 `go` 目录运行

```sh
go run ./cmd/learn 251
go test -v ./_work -run '^Test251'
```

在 `_work/251_followlisting.go` 补全 `FollowCatalog`。先读[用例](../go/learn/251_followlisting_test.go)，再对照[参考实现](../go/learn/251_followlisting.go)。

## 拆成两个互不替代的问题

先用 `net/url` 解析地址。来源由协议、主机和端口决定。路径只决定从该部署的哪里发请求。把主机名与 `api.deepseek.com` 比较，HTTPS 默认端口 443 与省略端口等价。把域名后面再接上 `.invalid`，即使前半段完全相同，也不能通过。

再把模型表补齐成第 249 章的完整条目。保留所有值，只交换两行的位置。阅读器里的简化练习只比较名字和顺序，进阶版还会把每项描述、图片目标和工具更新方式一起比较。

| 来源 | 表的变化 | 有授权时的目录读取 |
| --- | --- | --- |
| 官方，路径改变 | 完整副本 | 一次 |
| 官方，端口改成 9443 | 无 | 零次 |
| 官方 | 调换顺序 | 零次 |
| 相似域名 | 无 | 零次 |

## 进阶实作　识别相同来源和相同目录

```sh
go run ./cmd/learn -deep 251
go test -overlay=./_deep251/overlay.json -v ./internal/discovery -run '^TestDeep251'
```

在 `_deep251/official.go` 重建 [`FollowsPublicListing`](../go/internal/discovery/official.go)，用[进阶测试](../go/internal/discovery/deep251_test.go)检查。

在 `go` 目录单独跑一次完整条件表。测试在进程内代替网络读取，既无需申请账号，也不会向示例域名发送请求。

```sh
go test -v ./internal/discovery -run '^TestOfficialDirectory$'
```

从[共享夹具](../tests/fixtures/official-models.json) 找到 `copy` 和 `reordered`。两组初始配置都显式给过列表。若用第 250 章的 `Explicit` 当刷新开关，第一组就会少读一次。如果只比较集合，第二组会多读一次。两种错误都能被读取计数直接定位。

## 原版 DSH 如何做两次判断

[`OFFICIAL_ORIGIN`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/config.ts#L13-L19) 取来源，[`isBuiltInCatalog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/config.ts#L139-L141) 判断解析后的每一行是否和内建表深度相等，最后 [`listed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/config.ts#L52-L60) 把两者合并。和 [TypeScript 提供方](../ts/official-provider.ts) 对照，看看目录地址为什么固定在来源根路径。

[原版组件测试](../tests/official-provider-peer.mjs) 在隔离子进程中载入固定版本的模型服务和认证插件，用合成值拦截读取。测试还检查只使用当前路线的请求头，并拒绝重定向。这里没有对真实服务的余额、权限或上线模型作判断。

[250 为什么写空表会隐藏选项](250-replacecatalog.md) ← [全书目录](README.md) → [252 凭据没填和填错在哪一步分开](252-absentkey.md)
