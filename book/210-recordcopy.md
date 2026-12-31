# 210 两次同时修改会丢掉哪一次

## 只锁最后一次赋值不够

假设我们临时用一个整数表示第几次更新。两个操作都先读到 7，分别算出 8，最后即使按顺序保存也只得到 8。期望是 9。只锁最后一次赋值，仍然允许两位写入者拿同一个旧值做计算。

先看另一个更隐蔽的问题。Go 的 `map` 复制变量后还会共享底层数据。把一份数据交给编辑函数，它还没返回，别的读者就可能看到改动。若编辑函数后来报告失败，已发布的记录也被改坏了。

在 `go` 目录运行

```sh
go run ./cmd/learn 210
go test -v ./_work -run '^Test210'
```

在 `_work/210_recordcopy.go` 补全 `CopyFields`。先读[用例](../go/learn/210_recordcopy_test.go)，再对照[参考实现](../go/learn/210_recordcopy.go)。

先试 `out := fields`，修改副本，再看旧表。然后新建映射逐项复制。这里的值都是字符串，拷贝一层就够。在真实的 `Record` 中，除了环境引用映射，还有一段 JSON 字节，同样需要复制。

## 把读取和提交排成一笔

[并发测试](../go/internal/credentials/authorization_test.go) 同时启动 24 次更新，每次读取当前版本、加一、返回新记录。最终读到 24，修改取出的字节后，下一次再读仍然能正确解析。再看进阶用例，监听者看到价格更新后立即登记税率。若在写锁内调用监听者，第二次写会等待自己释放锁。

## 进阶实作　围住一次完整的读改写

```sh
go run ./cmd/learn -deep 210
go test -overlay=./_deep210/overlay.json -v ./internal/credentials -run '^TestDeep210'
```

在 `_deep210/store.go` 重建 [`change`](../go/internal/credentials/store.go)，用[进阶测试](../go/internal/credentials/deep210_test.go)检查。

Go 在写锁内做读改写，提交后把通知排队，放掉锁再分发。[TS 的 EnvironmentCredentials](../ts/credentials.ts) 用串行 Promise 和结构化复制保护记录，失败后下一次提交仍能继续。编辑函数返回空表示保持原状，删除必须单独提出。

## 原版 DSH 还要处理其他进程

[`modifyRecord`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials-local/src/index.ts#L692-L724) 在文件锁内与磁盘重新核对，再运行编辑函数，原子写成功后才改变内存和通知。[`enqueue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials-local/src/index.ts#L747-L752) 串行同一服务的操作。[`notifyRecordUpdated`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials/src/index.ts#L309-L320) 只把记录键交给观察者。课程实现限制在进程内，真实环境值不落盘。因此本实验验证了同一服务的并发更新，未覆盖原版多个进程共同编辑凭据文件。

[209 缺少密钥与填错密钥有何不同](209-authpick.md) ← [全书目录](README.md) → [211 两次点授权会弹出两个流程吗](211-flowowner.md)
