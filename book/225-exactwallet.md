# 225 余额多出来的小数位去哪了

## 小数原文也属于接口约定

用量页面同时出现普通钱包和奖励钱包。平台返回的金额可能长成 `1.00000000000000001`。如果第一步先转成 `float64`，再格式化回文本，末尾的 1 可能消失。用户只是想读平台的结果，系统此刻没有算术任务。

在 `go` 目录运行

```sh
go run ./cmd/learn 225
go test -v ./_work -run '^Test225'
```

在 `_work/225_exactwallet.go` 补全 `WalletText`。先读[用例](../go/learn/225_exactwallet_test.go)，再对照[参考实现](../go/learn/225_exactwallet.go)。

## 保留原文，单独检查语法

先把练习改为调用 `strconv.ParseFloat` 后重新输出。把高精度和指数两个样本各跑一次，分别观察精度和书写形式发生什么变化。即使数学意义相近，原样返回的契约也已经被破坏。

1. 检查币种。当前接口接受 CNY 和 USD。无法识别的币种不能默认归到某一个钱包。
2. 接受数字、小数点、可选负号和指数。`-.5e-2` 有合法的尾数和指数，`3e` 缺少指数部分，`NaN` 也不在这份文本语法里。
3. 验证通过就交回原字符串。把 `2E+3` 放进测试，输出还要保留大写的 E 和正号。

阅读器里的四个选项分别覆盖精度、合法指数、金额错误和币种错误。这里的金额全部是合成数据。

## 进阶实作　拒绝只通过一半的钱包快照

```sh
go run ./cmd/learn -deep 225
go test -overlay=./_deep225/overlay.json -v ./internal/account -run '^TestDeep225'
```

在 `_deep225/details.go` 重建 [`parseBalance`](../go/internal/account/details.go)，用[进阶测试](../go/internal/account/deep225_test.go)检查。

进阶版收到两组钱包。先判断两个字段是否存在且确实是数组。空数组意味着没有条目，字段缺失意味着快照不完整。再检查每一个条目。用例把奖励钱包的币种改错，普通钱包虽然完整也不能作为一次完整读取交付。

继续看 [余额读取](../go/internal/account/details.go)。授权过期时返回空结果，单次字段异常时返回 `failed`。这个页面不会拿昨天的余额填补今天的读取失败。[TypeScript 对照](../ts/account-details.ts) 同样逐项验证并保留金额字符串。

## 原版 DSH 为什么分两层校验

[`decimal`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/details.ts#L13-L17) 把值类型和文本范围同时固定下来。[`bonusWallets`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/details.ts#L52-L59) 单独投影两类钱包，让展示层知道每一项来自哪里。[`readAccountDetail`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/details.ts#L71-L79) 再区分普通资料读取失败和明确的授权拒绝。上一章能沿用成功的资料，这一章不能把那条规则原封不动搬来。

[224 刚登录为什么不用再查一次资料](224-profileonce.md) ← [全书目录](README.md) → [226 一条坏通知会拖垮整个列表吗](226-noticeroute.md)
