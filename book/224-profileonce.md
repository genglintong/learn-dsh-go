# 224 刚登录为什么不用再查一次资料

## 刚完成交换就能看到资料

账号交换成功时，平台有时顺便返回一份用户资料。若界面立即再发起一次查询，会多一次往返。若之后永远复用交换结果，用户后来修改的资料又不会出现。把两次读取放到一起，先想清楚一份资料到底可以用几次。

在 `go` 目录运行

```sh
go run ./cmd/learn 224
go test -v ./_work -run '^Test224'
```

在 `_work/224_profileonce.go` 补全 `ContactChoice`。先读[用例](../go/learn/224_profileonce_test.go)，再对照[参考实现](../go/learn/224_profileonce.go)。

## 先做字段选择，再决定何时读取

第一步的输入只是三个布尔量，依次表示首选号码、备用号码和邮件是否有内容。全部可用时选择第一项。把首选关掉，结果退到备用项。再把备用关掉才选邮件。都没有就保持空值，不能编造一个展示文本当作后续判断的依据。

第二步把布尔量还原为结构体字段。邮件必须出现，内容可以是空字符串。备用号码可以缺失。身份对象也可以缺失，若它存在，就要检查名字字段是否合法。只用 Go 的 `string` 会让缺失和空字符串混成一个状态。

## 进阶实作　从平台用户字段投影出资料

```sh
go run ./cmd/learn -deep 224
go test -overlay=./_deep224/overlay.json -v ./internal/account -run '^TestDeep224'
```

在 `_deep224/details.go` 重建 [`parseProfile`](../go/internal/account/details.go)，用[进阶测试](../go/internal/account/deep224_test.go)检查。

看 [GetProfile](../go/internal/account/details.go) 里两份数据的寿命。交换附带的首次资料只能消费一次。最近成功的资料可以在后续读取临时失败时兜底，但必须属于同一轮登录。返回给界面的对象是副本，界面不能借着修改指针改变缓存。

把共用实验想成四个动作。第一次读使用交换结果，后端资料接口计数为零。再读一次，计数为一，拿到更新。第三次返回损坏的数据，计数为二，继续显示第二次的有效资料。若收到明确的授权拒绝，服务会清掉登录，不能继续显示旧身份。

## 原版 DSH 的两个缓存入口

[`projectProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/details.ts#L28-L35) 只负责把平台结构投影成界面需要的字段。[`initialProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L347-L356) 取完立即删除，避免一次性快照永远压住后续请求。[`getProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L229-L240) 在失败时检查最近成功的资料是否仍适用。对照 [TypeScript 投影](../ts/account-details.ts) 和 [服务入口](../ts/account.ts)，把选择字段与判断资料归属分开，才能单独测试每一层。

[223 第二次登录怎样认出这台设备](223-devicecycle.md) ← [全书目录](README.md) → [225 余额多出来的小数位去哪了](225-exactwallet.md)
