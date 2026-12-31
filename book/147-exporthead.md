# 147 下载前先问一句文件在不在

## 先看请求，再开文件

第 146 章已经能生成 Markdown。若页面只想知道有没有这份记录，下载整份归档再看看大小十分浪费。现在把“定位会话”和“写出字节”分开。在 `go` 目录启动只读演示服务。

```sh
go run ./cmd/export --demo --serve
```

记下它打印的端口，保持这个终端不动。在另一个终端先执行 `read -r port`，输入刚才的数字并回车，再执行下面三条请求。练习结束回到第一个终端按 Ctrl+C。

```sh
url="http://127.0.0.1:$port/api/session.markdown"
curl -sSI -H 'X-DSH-Lesson: local' "$url?sessionId=alpha"
curl -sS -H 'X-DSH-Lesson: local' "$url?sessionId=alpha"
curl -sSI -H 'X-DSH-Lesson: local' "$url?sessionId=absent"
```

第一条有 200 和 Markdown 的媒体类型，第二条有那三行笔记，第三条为 404。删掉自定义头会得到 403。这个固定的头能区分普通网页请求，知道约定的本机进程也可构造它。因此演示只绑定回环端口，别把它转发到公网。

在 `go` 目录运行

```sh
go run ./cmd/learn 147
go test -v ./_work -run '^Test147'
```

在 `_work/147_exporthead.go` 补全 `ExportResponse`。先读[用例](../go/learn/147_exporthead_test.go)，再对照[参考实现](../go/learn/147_exporthead.go)。

## 拆开两条互相独立的轴

先给状态码写四行测试。没有会话编号为 400，读操作失败为 500，读成功但查无此项为 404，其余为 200。再让每一行分别跑 GET 和 HEAD。若你只在成功分支检查方法，失败的 HEAD 仍可能带上错误正文。

## 原版 DSH 如何处理选择

先由 [`SESSION_LOG_EXPORT_PATH`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/routes.ts#L1-L10) 找到 ZIP 路由，[`sessionLogExportResponse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/index.ts#L173-L187) 验证后代选项。把 `includeDescendants=1` 当真会意外扩大下载范围，原版只接受明确的布尔写法。[`sessionMarkdownResponse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/index.ts#L132-L158) 选择可读快照。两条路由都在 [`apply`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/index.ts#L80-L101) 中注册 HEAD。成功的 HEAD 不能证明最后一个附件读得完。

## 进阶实作　明确两个下载路由的选择规则

```sh
go run ./cmd/learn -deep 147
go test -overlay=./_deep147/overlay.json -v ./internal/sessionexport -run '^TestDeep147'
```

在 `_deep147/http.go` 重建 [`Select`](../go/internal/sessionexport/http.go)，用[进阶测试](../go/internal/sessionexport/deep147_test.go)检查。

对照 [TS 的 select](../ts/export-http.ts) 与 [Go 的请求入口](../go/internal/sessionexport/http.go)，重复出现编号时，Markdown 取首个，ZIP 取末个。课程还拒绝路径分隔符和特殊目录名。用[共享契约](../tests/session-export.mjs)检查对外错误，响应中不应该出现测试目录。

[146 工具参数为什么不能直接缩进](146-argorder.md) ← [全书目录](README.md) → [148 查询补出的结尾能不能装进归档](148-rawprefix.md)
