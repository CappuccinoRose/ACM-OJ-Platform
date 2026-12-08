# 队列消息契约（Redis Streams）

本文件与 `openapi.yaml` 同批评审，是业务后端与判题引擎之间的唯一消息口径。
队列按后端隔离，生产只启用一个消费者；开发/测试可同时启用三套，互不抢任务。

## 流与消费组

| 用途 | 键 | 消费组 |
|---|---|---|
| 任务流（Go） | `judge:tasks:go` | `judge-workers-go` |
| 任务流（Spring） | `judge:tasks:spring` | `judge-workers-spring` |
| 任务流（FastAPI） | `judge:tasks:fastapi` | `judge-workers-fastapi` |
| 结果流（Go） | `judge:results:go` | `result-workers-go` |
| 结果流（Spring） | `judge:results:spring` | `result-workers-spring` |
| 结果流（FastAPI） | `judge:results:fastapi` | `result-workers-fastapi` |
| 已投递集合 | `judge:queued:<owner>` | — |
| 执行心跳 | `judge:heartbeat:<submissionId>` | —（TTL 90 秒） |

规则：

- 每个任务携带 `owner`，引擎只把结果发布到对应 owner 的结果流。
- 引擎在结果发布成功后才 ACK 任务；发布失败留在 PEL，由 `XAUTOCLAIM` 重投。
- 中台在终态写入成功后才 ACK 结果；重复结果由条件更新丢弃。
- 消息只包含状态与摘要，不包含任何用例输入/输出。

## 任务消息

```json
{
  "schemaVersion": 1,
  "submissionId": 123456789012345678,
  "publicId": "01J8ZQ7K3M4N5P6Q7R8S9T0V1W",
  "problemId": 1001,
  "userId": 2001,
  "owner": "go",
  "language": "cpp",
  "code": "#include <bits/stdc++.h>\n...",
  "timeLimitMs": 1000,
  "memoryLimitMb": 256,
  "caseVersion": 7,
  "caseCount": 20,
  "traceId": "4f9c2a7d8e1b4c6f9a0d3e5f7b8c1d2e",
  "enqueuedAt": "2026-12-08T10:00:00.000+08:00"
}
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schemaVersion` | integer | 是 | 固定 1 |
| `submissionId` | integer | 是 | Snowflake 内部编号，仅内部使用 |
| `publicId` | string(26) | 是 | ULID，对外唯一标识 |
| `problemId` | integer | 是 | 题目编号 |
| `userId` | integer | 是 | 提交者 |
| `owner` | string | 是 | `go`、`spring`、`fastapi` 之一 |
| `language` | string | 是 | `c`、`cpp`、`java`、`python`、`go` |
| `code` | string | 是 | 源代码，≤ 64KB |
| `timeLimitMs` | integer | 是 | 受理快照 |
| `memoryLimitMb` | integer | 是 | 受理快照 |
| `caseVersion` | integer | 是 | 受理快照，引擎按此版本读用例 |
| `caseCount` | integer | 是 | 受理快照 |
| `traceId` | string(32) | 是 | 链路标识 |
| `enqueuedAt` | string | 是 | RFC3339 带时区、毫秒 |

## 开始事件

```json
{
  "schemaVersion": 1,
  "submissionId": 123456789012345678,
  "publicId": "01J8ZQ7K3M4N5P6Q7R8S9T0V1W",
  "owner": "go",
  "startedAt": "2026-12-08T10:00:01.000+08:00",
  "traceId": "4f9c2a7d8e1b4c6f9a0d3e5f7b8c1d2e"
}
```

开始事件用于把记录从 `PENDING` 条件更新为 `JUDGING`，同时刷新心跳键。

## 结果消息

```json
{
  "schemaVersion": 1,
  "submissionId": 123456789012345678,
  "publicId": "01J8ZQ7K3M4N5P6Q7R8S9T0V1W",
  "owner": "go",
  "status": "WRONG_ANSWER",
  "judgeTimeMs": 42,
  "judgeMemoryKb": 18320,
  "errorMessage": "case 3: output mismatch",
  "details": [
    {"caseNo": 1, "status": "ACCEPTED", "timeMs": 12, "memoryKb": 16200},
    {"caseNo": 2, "status": "ACCEPTED", "timeMs": 15, "memoryKb": 17000},
    {"caseNo": 3, "status": "WRONG_ANSWER", "timeMs": 42, "memoryKb": 18320}
  ],
  "traceId": "4f9c2a7d8e1b4c6f9a0d3e5f7b8c1d2e",
  "finishedAt": "2026-12-08T10:00:03.000+08:00"
}
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schemaVersion` | integer | 是 | 固定 1 |
| `submissionId` | integer | 是 | Snowflake 内部编号 |
| `publicId` | string(26) | 是 | ULID |
| `owner` | string | 是 | 结果流归属 |
| `status` | string | 是 | 六个终态之一，不允许 `PENDING`、`JUDGING` |
| `judgeTimeMs` | integer | 是 | 最大单用例耗时 |
| `judgeMemoryKb` | integer | 是 | 峰值内存 |
| `errorMessage` | string/null | 否 | ≤ 512 字符，不含用例内容与宿主路径 |
| `details` | array | 否 | 最多 50 条，只含 caseNo/status/timeMs/memoryKb |
| `traceId` | string(32) | 是 | 链路标识 |
| `finishedAt` | string | 是 | RFC3339 带时区、毫秒 |

引擎发布失败重试三次，仍失败进入死信；死信重放只由运维脚本执行，不开放 HTTP 接口。

## Pub/Sub 推送

- 频道：`ws:submission:<publicId>`
- 载荷：结果消息中的 `publicId`、`status`、`judgeTimeMs`、`judgeMemoryKb`
- 只推送终态；推送失败由前端轮询兜底，不影响终态回写。
