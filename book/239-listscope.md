# 239 切换账号后为什么不能复用旧目录

第一次打开时，A 能选到商店的专用模型。用户退出后，B 在同一个进程里登录。两个请求都指向 `/models`，上次的结果还有九分钟才过期。若直接按地址和时间命中，B 就能看到 A 的模型目录。

在 `go` 目录运行

```sh
go run ./cmd/learn 239
go test -v ./_work -run '^Test239'
```

在 `_work/239_listscope.go` 补全 `ReuseListing`。先读[用例](../go/learn/239_listscope_test.go)，再对照[参考实现](../go/learn/239_listscope.go)。

## 失效发生在查年龄之前

基础题不给你真实凭据，用正整数表示授权代次。把之前的状态设为 `shop、1`，逐项修改新状态，观察每次只改变一个条件的结果。

1. 地址和代次相同，允许继续检查年龄。
2. 地址变成 `backup`，丢弃旧目录。即使模型编号碰巧相同，模型能力也可能不同。
3. 地址没变，授权代次从 1 变成 2，同样失效。
4. 代次为零表示没有授权。即使前后都是零也不能命中。

如果只写 `oldEpoch == nextEpoch`，最后一个反例就会失败。后面章节里的缓存刷新与请求合并都必须先经过这一步。

## 进阶实作　给缓存明确的归属

```sh
go run ./cmd/learn -deep 239
go test -overlay=./_deep239/overlay.json -v ./internal/discovery -run '^TestDeep239'
```

在 `_deep239/cache.go` 重建 [`scopeOf`](../go/internal/discovery/cache.go)，用[进阶测试](../go/internal/discovery/deep239_test.go)检查。

真正的授权由一组 HTTP 头表示。把同一组头按不同顺序插入 map，输出应当一致。再只改头名称或其中一个值，作用域就要改变。不要用打印这些值的办法做实验，测试直接比较相等与否。Go 用排序后的 JSON 对象计算内部摘要，[TypeScript 目录缓存](../ts/model-listing-cache.ts) 在进程内独立完成归属判断。两者不交换这个内部键。

## 原版 DSH 如何处理旧目录

[`serializeAuthHeaders`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/auth-headers.ts#L5-L11) 稳定化认证头的顺序，[`view`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts#L83-L95) 把授权与地址放在一起判断。进入 [`rescope`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts#L115-L124) 后，比清空当前列表更重要的是终止旧计时器、取消旧请求并推进代次。只清空列表会留下一个窗口，旧网络响应可能在 B 登录后才到达。第 241 章会安排这个故障。

[238 选项里没有的模型还能继续用吗](238-offered.md) ← [全书目录](README.md) → [240 第一次等待与第二次刷新有什么区别](240-listwait.md)
