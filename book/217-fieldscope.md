# 217 账号层覆盖了哪些请求字段

## 给同一服务的两种请求配不同字段

平台地址已经选定。部署还有一组基础请求头，读取账号资料时要叠上一层设置。直接拿基础对象做原地修改，下一次登录初始化就会继承仅供资料请求使用的字段。复制整个对象能隔离两次请求，同一字段里还可能装着好几对设置，又该怎么合并？

这次用两件衣服的属性代替任何真实请求头。输入 `size=M`、`tone=red`。上层只想把颜色改成蓝色。整段替换会把尺寸一起弄丢。

在 `go` 目录运行

```sh
go run ./cmd/learn 217
go test -v ./_work -run '^Test217'
```

在 `_work/217_fieldscope.go` 补全 `OverlayPairs`。先读[用例](../go/learn/217_fieldscope_test.go)，再对照[参考实现](../go/learn/217_fieldscope.go)。

## 一份顺序加一份当前值

从一个最直观的 Go 写法开始，把两层输入依次写进 `map`，再遍历输出。值覆盖是对的，迭代顺序却没有保证。测试希望键第一次出现的位置固定，这样每次合并都能得到同样的结果。

1. 准备 `keys` 和 `values`。前者按首次出现的顺序追加名称，后者保存当前值。
2. 依次遍历基础层和覆盖层。用 `strings.Cut` 切第一个等号。`style=a=b` 必须留下完整的 `a=b`，名字为空或没有分隔符时跳过。
3. 只有名字从未见过才往切片追加，赋值则每次执行。沿 `keys` 取回最终值，验证原来的基础切片仍然是红色。

阅读器的第三种输入会增加一个属性，前两项的位置不变。再尝试用空字符串覆盖某个属性，区分压根没有该键和键的值刚好为空。

## 进阶实作　合并同名字段而不改写原输入

```sh
go run ./cmd/learn -deep 217
go test -overlay=./_deep217/overlay.json -v ./internal/account -run '^TestDeep217'
```

在 `_deep217/platform.go` 重建 [`mergeCookies`](../go/internal/account/platform.go)，用[进阶测试](../go/internal/account/deep217_test.go)检查。

真实合并处理的是一整行。先分成各个字段，再重复刚才的算法。读 [Go 平台配置](../go/internal/account/platform.go) 的 `newPlatform`，比较 `common` 和 `details`。看 [TypeScript 的 merge](../ts/account-platform.ts) 如何利用 `Map` 保存首次插入的顺序。这里用纯函数做实验，无须打开浏览器的个人数据目录。

## 原版 DSH 哪些地方允许覆盖

先看 [`platformHeaders`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/protocol.ts#L67-L79)，它会在合并之前拒绝宿主保留的字段，同一个头用两种大小写也不能声明两遍。接着读 [`mergePlatformCookies`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/client-metadata.ts#L9-L19) 的等号位置和覆盖顺序。最后到 [`accountRequestHeaders`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L151-L156) 看两组头如何保持独立。通用头的检查和单行内的同名值覆盖，发生在两个不同层次。

[216 浏览器返回时要找哪个端口](216-returnport.md) ← [全书目录](README.md) → [218 为什么网络成功仍可能登录失败](218-replylayers.md)
