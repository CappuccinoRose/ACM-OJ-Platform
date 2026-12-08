# oj-common

三套后端、网关、引擎与前端共享的协议与常量，**不含业务逻辑，不依赖任何业务包或数据库驱动**。

| 路径 | 内容 |
|---|---|
| `proto/openapi.yaml` | 唯一接口契约（OpenAPI 3.1，34 个接口） |
| `proto/messages.md` | Redis Streams 任务/结果消息契约 |
| `constants/constants.yaml` | 状态、错误码、语言白名单、限制、队列名、缓存 TTL |
| `gen/go`、`gen/java`、`gen/python`、`gen/ts` | 由契约生成的类型，进入版本库 |

生成物新鲜度检查在 CI 中执行：源文件或生成器版本变化后，必须同轮更新四个 `gen` 目录。
M0 先冻结契约与常量，M1 接入 oapi-codegen、openapi-generator、datamodel-codegen、
openapi-typescript 并补齐 `scripts/` 下的生成与新鲜度检查脚本。

约束：

- 修改 `openapi.yaml` 必须同步 `constants.yaml` 与三套实现；
- 破坏性变更双版本并存至少一个迭代；
- 生成物不得手工编辑。
