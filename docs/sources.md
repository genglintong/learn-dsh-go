# 上游源码与课程参考

DeepSeek Harness 上游基线为 `841f76d3c51966375ebed9b25512ebce4ac02079`。从架构和包地图进入，再根据下面的运行路径读实际实现。课程 Go 与 TS 维护同一行为契约，示例代码为独立实现。 [上游架构](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/docs/architecture.md) · [包地图](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/README.md)

| 先读这里 | 找什么 | 课程实现的选择 |
| --- | --- | --- |
| [agent.ts](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L323) | 找 `turn/start`、`step/start`、助手消息落点和 `tools.execute`。 | 一个 turn 内限制模型调用次数，使用显式消息切片和本地事件。 |
| [registry.ts](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/registry.ts#L17) · [pipeline.ts](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L87) | Registry 声明作用域服务，pipeline 编排调度、准备、执行和结果校验。 | 固定工具插件，按调用顺序执行，并发工具批次作为源码阅读。 |
| [sdk-minimal 的配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml) | 找 Cordis 配置如何装配一个完整 runtime。 | 启动时手动注入 provider 和 registry，profile 控制工具可见性与调用权限。 |
| [session types](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/types.ts) · [JSONL persistence](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/README.md) | 区分逻辑 SessionEvent、投影和持久化后端。上游在 turn 中追加具体事件，也能记录中止。 | 以成功 turn 为提交边界，每回合一个不可变 JSON 文件，重放读取记录。 |
| [DeepSeek adapter](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts) · [上游 SSE](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L13) · [API 文档](https://api-docs.deepseek.com/api/create-chat-completion/) | 跟一遍 provider 序列化、请求和流解析。固定上游的 DeepSeek adapter 走 Messages 协议。 | 练习使用 Chat Completions 的文本及函数工具子集。 |
| [SDK 包地图](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/README.md) · [SDK server](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L142) | 找 transport、服务对象和推送通知。 | 自定义小型方法集，终端请求、独立 SDK 和其他语言调用共享同一进程边界。 |

## 跟一条失败路径读上游

- 从 `Agent.step` 进入准备请求、把上下文加入 session、接收模型流。再读 `buildRequest`，定位 request header 和工具集更新何时进入 session。 [准备和接收](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L422) · [构建请求](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L645)
- 找到 `openTurnClosers` 对不完整工具生命周期分类及合成关闭的过程。将其与课程的查询状态对照，区分提交后的会话投影和只用于诊断的尝试证据。 [尾部修复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L53) · [贯穿实验](labs/attempts.md)

## 教程组织

- 按可观察能力切阶段，并给每阶段一个独立测试入口。 [CodeCrafters Build Your Own Redis 课程定义](https://github.com/codecrafters-io/build-your-own-redis/blob/main/course-definition.yml)
- 先复现重启后状态消失，再用真实进程证明持久化。 [Let’s Build a Simple Database 第 5 章](https://cstack.github.io/db_tutorial/parts/part5.html)
- 从会失败的骨架出发，先验证一段，再回归已完成的行为。 [MIT 6.5840 Raft Lab](https://pdos.csail.mit.edu/6.5840/labs/lab-raft1.html)
