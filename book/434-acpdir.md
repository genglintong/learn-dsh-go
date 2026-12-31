# 434 同一间店换了路径还能恢复吗

店主从 `/work/shop` 打开会话，第二天从快捷入口 `/work/counter` 恢复。两个名字指向同一目录时，比较字符串会让店主找不到昨天的记录。反过来，只认会话编号会让隔壁分店接手原来的工具上下文。

先记住三个对象。`cwd` 指工作目录，会话头保存创建时的目录，连接内的活动表保存正在使用的会话。恢复操作必须同时核对这三者。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 434
go test -v ./_work -run '^Test434'
```

打开 `_work/434_acpdir.go`，补全 `MatchCounter`。先读[测试输入和预期](../go/learn/434_acpdir_test.go)，再核对[参考实现](../go/learn/434_acpdir.go)。

## 第二步　把文件系统变成可控制的输入

先用一个 `map[string]string` 模拟成功解析的路径。查不到某个键，代表那一次解析失败。这让“只失败一边”也能稳定重现。

| 保存值 | 本次入口 | 解析结果 | 采用的判据 |
| --- | --- | --- | --- |
| shop | counter | 都到 shop | 物理路径相等 |
| shop | branch | 各自存在 | 物理路径不同 |
| shop | counter | 仅 counter 能到 shop | 原路径不同 |
| shop | shop/. | 都缺失 | 清理后的原路径相等 |

表格略去了公共的绝对路径前缀。先用 `filepath.IsAbs` 拦截相对路径，随后用两次带 `ok` 的 map 读取。只有两个布尔值同时成立，才可以比较解析结果。这一小步避免了把两个空字符串误判为相同目录。

## 用反例检查实现

在第三行只替换解析成功的变量。你会得到 `shop == shop`。这个比较偷用了两种含义，一个是保存的名字，一个是本次解析的结果。撤销对输入变量的覆盖，用四个局部变量保留两套证据。

第四行返回真只说明原记录和申请指向相同名称。它没有承诺目录存在、可以写文件，后续 IO 依然需要检查。

## 原版 DSH 怎样处理这一步

- [`validateWorkspaceParams`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L509-L518)　参数在创建和恢复前都要通过绝对路径检查。留意附加目录为空与真的要求第二个工作区的差别。
- [`resumeSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L241-L256)　沿同一个会话标识找持久化头，追踪子代理、正在激活、目录不符各在哪一步返回。
- [`sameDirectory`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L521-L529)　一边失败时再读 catch 中比较的两个实参。两边都应取原路径进行词法比较。

原版先检查活动表及正在激活的集合，再从存储取会话头。Go 的 `server.open` 在单个输入循环内顺序完成激活，用 `SameDirectory` 处理比较。TS 的 `same` 从文件系统获取两侧真实路径。三端都不会把一个子代理的会话直接交给编辑器作为根会话。

## 进阶实作　同一间店换了路径还能恢复吗

```sh
go run ./cmd/learn -deep 434
go test -overlay=./_deep434/overlay.json -v ./internal/acp -run '^TestDeep434'
```

编辑 `_deep434/session.go` 中的 `SameDirectory`。检查[进阶断言](../go/internal/acp/deep434_test.go)，再对照 [Go 运行时](../go/internal/acp/session.go)和 [TypeScript 的 `same`](../ts/acp.ts)。

这里改用 `t.TempDir` 和真正的符号链接。先让链接可用，再把目标目录改名，核对第二次判断。若缓存了解析成功的结果，最后一步会失败。也可以把创建链接的动作换成创建普通目录，预测哪条断言会翻转。下一章再看关闭后的记录怎么出现在编辑器列表中。

[433 编辑器连上以后先问什么](433-acphello.md) ← [全书目录](README.md) → [435 下一页凭什么从这里继续](435-acpkey.md)
