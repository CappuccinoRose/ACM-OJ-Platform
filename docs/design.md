# ACM-OJ 系统设计基线

| 项目 | 内容 |
|---|---|
| 文档版本 | V1.0 |
| 编制日期 | 2026-12-08 |
| 文档状态 | 实施基线（冲突已裁决） |
| 适用范围 | 前端、网关、三套业务后端、判题引擎、测试、部署、对照实验 |
| 替代关系 | 合并《ACM-OJ 系统设计说明书-全册定稿》与《ACM-OJ 项目目录与前后端契约说明》；两份源文档冲突处，以本文第 0 章为准 |

一句话概括本项目的工程纪律：**公共只有一份，实现彼此隔离，契约单向派生，边界写进目录；三套后端对外等价，判题引擎只做一份。**

---

## 0. 冲突裁决

### 0.1 C1–C8 的唯一结论

| 编号 | 冲突点 | 唯一结论 | 落地位置 |
|---|---|---|---|
| C1 | 前端技术栈与渲染方式 | 采用 **Vue 3 + Vite + TypeScript + Element Plus + Pinia + Axios + Monaco + KaTeX 的纯 SPA**。不采用 Nuxt，不采用 SSR，不引入 BFF。生产由网关托管 `dist` 静态资源；开发由 Vite 代理 `/api` 到网关。首屏与 SEO 不作为本项目目标 | 第 7 章 |
| C2 | 接入层与网关 | 采用**独立 Go 网关 `oj-gateway`**，不采用 Nuxt 服务端代理。链路固定为“浏览器 → 网关 → 后端”三段。网关负责静态资源、路由、`traceId`、令牌有效性预检、基础设施级限流、WebSocket 协议升级转发；业务权限、业务限流、数据校验在后端。生产固定单一上游，只有开发/测试接受 `X-OJ-Backend` | 第 2.3、7.4 节 |
| C3 | Go 后端形态 | 采用 **Gin 单体**，单进程 `oj-server`，内部按 user、problem、submission、judge、notify、statistic、auth 七个模块组织。不采用 go-zero，不做 RPC 拆分。SpringBoot 为单应用 DDD 分层，FastAPI 为单 ASGI 应用 | 第 3 章 |
| C4 | 评测用例存储位置 | 评测用例放**独立 schema `oj_judge`**，与业务 schema `oj` 位于同一 MySQL 实例。业务账号对 `oj_judge.test_case` 只有 INSERT、DELETE 权限，没有 SELECT；对只读元信息视图 `oj_judge.test_case_meta` 有 SELECT 权限。引擎账号 `oj_engine_ro` 对 `oj_judge.test_case` 只有 SELECT 权限。用例正文只有引擎一个读取入口。`problem` 表保存 `case_count`、`case_bytes` 派生元信息，供管理端展示与发布校验，不读取正文 | 第 3.4、4.3 节 |
| C5 | 提交对外编号 | 提交内部主键 `id` 使用 **Snowflake 64 位整数**，`workerId` 由环境注入，检测到时钟回拨时拒绝启动；对外 `public_id` 使用 **ULID（26 字符）**。API、WebSocket、日志对外只出现 `public_id`；数据库关联只使用 `id`。不使用 Redis INCR 作为提交主键，避免 AOF 每秒同步在故障回退时产生重复编号 | 第 4.3、5.3 节 |
| C6 | 用例接口字段 | 用例接口**去掉 `type`**。`test_case` 只有评测用例，没有样例行、没有类型列。API-25 整体覆盖 1 至 100 条，每条 `input`、`output` 均不超过 64KB；API-26 只返回 `caseVersion`、`caseCount`、`caseBytes`、`updatedAt`，不返回正文或类型 | 第 5.3 节 |
| C7 | 容量口径 | 统一基线：日提交 **6000** 次，年约 **219 万**条，30 天热表 **18 万**条（按 20 万上限设计）；判题引擎 **3 节点 × 4 槽 = 12 槽**，平均 3 秒/次，持续处理 **4 次/秒**；5 次/秒峰值由队列吸收，持续超过 4 次/秒时扩到 **4 节点 16 槽**。接口层 50 次/秒、P95 200ms 是独立验收指标，不代表判题实时吞吐 | 第 8 章 |
| C8 | 不变量编号与定义 | 统一为 **13 条不变量**。INV-02 定义为“凭证或状态变更即全部令牌失效”；“密码只存不可逆摘要”单列为 **INV-13**。源文档 §7.6 把 INV-02 写成“密码不可逆”属于编号错误，本文修正 | 第 4.6 节 |

### 0.2 补充修正

| 编号 | 问题 | 唯一结论 |
|---|---|---|
| S1 | OpenAPI 存在两处“唯一来源” | 唯一源固定为 `packages/oj-common/proto/openapi.yaml`。`docs/api` 只放由它生成的 Redoc/Swagger HTML，不存第二份规范 |
| S2 | 契约说明写“判题引擎不得出现数据库驱动”，但引擎又需要按版本读用例 | 引擎**只允许**引入 MySQL 只读驱动，连接串只指向 `oj_judge`，账号只具备 SELECT；禁止访问业务库 `oj`，禁止 ORM，禁止任何写权限 |
| S3 | 源文档 32 个接口遗漏标签重命名/删除 | 补 API-33 `PUT /api/v1/admin/tags/{id}`、API-34 `DELETE /api/v1/admin/tags/{id}`，接口总数 **34**。API-07、API-08 明确管理员可见草稿/下架数据，不新增路径 |
| S4 | 删除操作是否使用 204 | 统一使用 **200 + `data: null`**，不使用 204，保证所有响应都有 `code`、`message`、`data`、`traceId` 四个字段 |
| S5 | 语言白名单与未实现能力 | V1 语言白名单固定为 `c`、`cpp`、`java`、`python`、`go`，对应五个判题镜像。样例在线自测不提供；死信重放不开放 HTTP 接口，只由运维脚本执行；登录失败锁定不在 V1 |
| S6 | 源文档容量与编号口径不一致 | 源文档中的“日增 1 万、30 天 30 万、引擎 2 节点、Redis 序号生成提交编号”不再采用，统一按 C5、C7 执行 |

---

## 1. 项目定位与三后端等价目标

### 1.1 项目定位

ACM-OJ 是一个面向内部算法训练的在线判题平台。V1 覆盖账号、题库浏览与检索、代码提交、异步判题、实时结果、提交记录、统计与后台管理。它的核心不是“再做一个 OJ”，而是用同一份业务契约验证三套后端实现：

- Go + Gin 单体；
- SpringBoot + DDD 分层单体；
- FastAPI + 异步单体。

三套后端共享同一份 OpenAPI、同一套 DDL、同一套错误码与状态机，但代码互不引用、独立编译、独立运行、独立测试。判题引擎只做一份，作为对照实验中的常量。

### 1.2 三后端等价目标

**必须一致**：

- 接口路径、HTTP 方法、请求与响应字段；
- HTTP 状态码与业务码；
- 状态流转、终态不可回退；
- 幂等行为、限流阈值；
- 表结构、索引、迁移脚本；
- 事务先后顺序、错误提示文案；
- 分页边界、排序稳定性、时间格式、空值表达。

**允许不同**：

- 内部模块划分与依赖注入方式；
- 日志格式与部署方式；
- 语言惯用写法，例如 Go 的显式错误返回、Java 的注解、Python 的类型标注。

**禁止的“特色”**：

- 引入语言专属中间件改变接口行为；
- 绕过公共包自行定义状态枚举或错误码；
- 在业务层直接拼接 SQL 而不走数据访问层；
- 三套后端之间互相引用源码。

### 1.3 非目标

V1 不做赛事、社区、成长体系、题解讨论、样例在线自测、死信 HTTP 重放、SSR/SEO、微服务拆分、Redis 之外的消息中间件、跨后端代码复用。

### 1.4 术语

| 术语 | 含义 |
|---|---|
| 中台 | 三套业务后端之一，负责鉴权、业务规则、落库、投递、结果回写与推送 |
| 引擎 | 判题引擎 `oj-judger`，独立进程，负责编译、执行、度量、判定、发事件 |
| 用例 | 评测数据，只有引擎能读，永不出网 |
| 样例 | 题面展示数据，存于 `problem` 表，可公开 |
| 终态 | ACCEPTED、WRONG_ANSWER、TIME_LIMIT_EXCEEDED、MEMORY_LIMIT_EXCEEDED、RUNTIME_ERROR、COMPILE_ERROR |
| 快照 | 受理时写入提交记录的题目限制、用例版本、用例数量、题目标题 |
| 冷热 | 近 30 天提交在主表，超期提交归档到同构归档表 |

---

## 2. 总体架构与主链路

### 2.1 架构原则

1. **隔离优先于复用**：判题执行只存在于独立进程，中台不链接编译器、不执行用户代码。
2. **显式优于隐式**：状态机、错误码、幂等键、用例版本都写成显式约定。
3. **一致性分层**：受理、终态写入、幂等判定、权限校验用强一致；统计、缓存、推送用最终一致。
4. **成本可测算**：容量、延迟、隔离强度给出数字与公式。
5. **冻结即边界**：本文件裁决的结论不因实现便利而改变；变更走显式修订。

### 2.2 分层与组件

| 层 | 组件 | 职责 | 明确禁止 |
|---|---|---|---|
| 接入层 | `oj-gateway` | 静态资源、路由、`traceId`、令牌有效性预检、基础设施限流、WS 升级转发、开发/测试分流 | 访问业务库；做角色/业务权限判断；缓存业务数据 |
| 中台层 | `oj-go`、`oj-spring`、`oj-fastapi` | 鉴权、业务规则、落库、任务投递、结果回写、统计、推送 | 调编译器；执行用户代码；读取用例正文 |
| 消息层 | Redis Streams | 任务排队、消费确认、重试、死信、结果回流 | 承载业务判断 |
| 引擎层 | `oj-judger` | 拉取任务、编译、执行、度量、判定、发布结果 | 写业务库；访问用户身份数据 |
| 存储层 | MySQL `oj`、`oj_judge`；Redis 0–3 逻辑库 | 事实持久化、缓存、队列、限流、发布订阅 | 在业务库存用例明文；队列库开启淘汰 |

### 2.3 请求链路

```text
浏览器
  │  HTTP/WS，同源
  ▼
oj-gateway
  ├─ 托管前端 dist 静态资源
  ├─ 生成/透传 X-Trace-Id
  ├─ 校验访问令牌签名与有效期（快速拒绝）
  ├─ 基础设施限流（按 IP、连接数、请求体大小）
  ├─ 开发/测试读取 X-OJ-Backend，映射到 go/spring/fastapi
  └─ 转发 /api/v1/* 与 /api/v1/ws 协议升级
        │
        ▼
  业务后端（三选一）
        │
        ├─ 重新校验 JWT，解析用户与角色
        ├─ 业务权限、业务限流、参数校验
        ├─ 读写 MySQL `oj`
        ├─ 写队列 `judge:tasks:<owner>`
        └─ 订阅 Redis Pub/Sub，向本机 WS 连接推送
```

网关不信任客户端传入的身份头。客户端传入的 `X-User-Id`、`X-User-Role` 一律剥离；网关校验令牌后可以注入内部头，但后端仍必须独立校验 JWT，形成双层防线。生产环境忽略 `X-OJ-Backend`，固定使用 `BACKEND_TARGET`。

### 2.4 判题主链路

| 阶段 | 执行方 | 关键动作 | 写入点 | 失败处理 |
|---|---|---|---|---|
| 受理 | 中台 | 鉴权、限流、参数校验、题目状态校验、幂等判定 | `submit_record` 写 PENDING 与快照 | 返回错误码，不产生任务 |
| 投递 | 中台 | 追加 `judge:tasks:<owner>`，同时写入 `judge:queued:<owner>` 集合 | 无（仅 Redis） | 不回滚记录，留给巡检补投 |
| 调度 | 引擎 | 消费任务、占用槽位、写心跳键、发布 started 事件 | Redis 心跳键 | 心跳缺失由巡检兜底 |
| 执行 | 引擎 | 准备容器、编译、逐用例运行、度量、判定 | 无 | 容器异常映射为运行时异常 |
| 回传 | 引擎 | 发布 `judge:results:<owner>` | 无 | 发布失败重试三次后进死信 |
| 落库 | 中台 | 校验结果、条件更新终态、更新统计 | `submit_record` 终态 | 已是终态则丢弃并记日志 |
| 推送 | 中台 | 按 `public_id` 发布到 Pub/Sub | 无 | 失败由前端轮询兜底 |

只有前三步在请求线程内。提交接口的响应时间与判题耗时完全解耦。

### 2.5 消息契约

任务流与结果流按后端隔离，避免三套消费者互相抢任务或重复判题：

- 任务流：`judge:tasks:go`、`judge:tasks:spring`、`judge:tasks:fastapi`
- 结果流：`judge:results:go`、`judge:results:spring`、`judge:results:fastapi`
- 任务消费组：`judge-workers-<owner>`
- 结果消费组：`result-workers-<owner>`

引擎按配置消费一个或多个任务流；每个任务带 `owner`，结果只发布到对应 owner 的结果流。生产只启用一个后端消费者；开发/测试可同时启用三套，各自使用独立流，互不干扰。

**任务消息**：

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

**开始事件**：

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

**结果消息**：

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

结果消息不含任何用例输入/输出。`details` 最多 50 条，超出部分只保留汇总计数。

### 2.6 实时推送

1. 前端调用 `POST /api/v1/ws/ticket` 获取一次性票据，票据 60 秒有效、只可使用一次、绑定用户。
2. 前端用票据建立 `GET /api/v1/ws?ticket=...`，网关转发协议升级，后端校验票据后建立连接。
3. 前端发送订阅消息 `{"type":"subscribe","publicIds":["..."]}`。
4. 中台在终态写入成功后，向 Redis Pub/Sub 频道 `ws:submission:<publicId>` 发布结果。
5. 所有中台实例订阅自己需要的频道；只有持有该用户连接的实例真正投递。
6. 连接断开或推送丢失时，前端以 3 秒间隔轮询提交详情；10 秒后放慢到 10 秒一次；到终态或 5 分钟超时停止。

服务端只推送终态，不推送中间态。推送失败不影响回写。

### 2.7 缓存与读路径

| 读场景 | 数据源 | 缓存 | 可接受不一致 | 失效方式 |
|---|---|---|---|---|
| 题目列表 | `oj.problem` | 条件哈希键，5 分钟 | 秒级 | 编辑后删前缀键 |
| 题目详情 | `oj.problem` | 题目键，30 分钟 | 秒级 | 编辑即删 |
| 标签全集 | `oj.tag` | 1 小时 | 分钟级 | 变更即删 |
| 我的提交列表 | `submit_record` + 归档表 | 不缓存 | 无 | 强一致 |
| 提交详情 | `submit_record` + 归档表 | 不缓存 | 无 | 强一致 |
| 用户统计 | `user` 冗余列 | 用户键，5 分钟 | 60 秒 | 终态回写后删 |
| 题目通过率 | `problem` 冗余列 | 题目键，10 分钟 | 60 秒 | 终态回写后删 |

### 2.8 关键架构决策

| 编号 | 决策 | 结论 | 代价与风险 |
|---|---|---|---|
| ADR-01 | 消息中间件 | Redis Stream + 消费组 + ACK + PEL，按后端分任务流/结果流 | PEL 会堆积，必须监控；无原生延时队列 |
| ADR-02 | 结果由谁落库 | 引擎只发事件，中台消费后写终态 | 状态可见延迟约百毫秒；多一次序列化 |
| ADR-03 | 隔离方案 | 容器为边界，容器内二次收紧 | 容器逃逸仍是主风险，运行时与内核版本必须锁定 |
| ADR-04 | 实时推送 | WS + 按提交订阅 + Redis Pub/Sub 扇出 | Pub/Sub 不保证送达，靠轮询兜底 |
| ADR-05 | 前端访问后端 | Vite SPA + 独立网关，浏览器不直连后端 | 网关是新增部署单元；换来三段链路与统一切换入口 |
| ADR-06 | 缓存策略 | Cache-Aside，写后删，TTL 兜底 | 存在秒级不一致窗口 |
| ADR-07 | 三套后端如何对齐 | OpenAPI 单一来源 + 契约测试进 CI | 契约与实现需双向维护 |
| ADR-08 | 冷热数据形态 | 同库归档表，不做分库分表 | 查询需路由两表；上量后再迁移 |
| ADR-09 | 用例读取与版本 | 引擎读副本，题目携带用例版本，版本不符重试或读主 | 多一个版本字段与校验分支 |
| ADR-10 | 幂等如何保证 | 唯一索引兜底 + 状态前置条件更新 + 短锁降竞争 | 唯一键冲突需返回首次结果而非报错 |
| ADR-11 | 用例隔离 | `oj_judge` 独立 schema + 非对称授权 | 同实例跨 schema 事务；拆实例时需 outbox |
| ADR-12 | 三套队列隔离 | 每套后端独立任务流/结果流，生产只启用一个消费者 | 需要引擎按 owner 路由结果 |

### 2.9 架构风险

| 编号 | 风险 | 触发条件 | 缓解 |
|---|---|---|---|
| A1 | 容器逃逸 | 运行时/内核漏洞、特权容器 | 禁特权、锁运行时与内核版本、seccomp、越界用例回归 |
| A2 | 用例泄漏 | 接口过滤遗漏、日志误打印、业务库账号可读用例 | 独立 schema、非对称授权、响应与日志双重过滤、抓包检查 |
| A3 | 三栈漂移 | 契约未进 CI、口头变更 | 契约校验阻断合并 |
| A4 | 队列与缓存互相挤占 | Redis 同库同实例、内存打满 | 逻辑库隔离、队列库禁淘汰、内存水位告警 |
| A5 | 判题镜像漂移 | 镜像未锁定 tag | 按摘要锁定，纳入发布清单 |
| A6 | 峰值排队误判为故障 | 巡检按排队时长判死 | 按消费组持有状态与心跳判死 |
| A7 | 主从延迟导致读旧用例 | 副本复制延迟 | 版本校验、短等待重试、失败读主 |

---

## 3. 技术栈与工程结构

### 3.1 技术栈

| 层 | 技术 | 版本基线 | 用途 |
|---|---|---|---|
| 前端 | Vue 3 + Vite + TypeScript | Vue 3.4+，Vite 5+ | SPA |
| UI | Element Plus | 2.x | 后台表单、表格、弹窗 |
| 状态 | Pinia | 2.x | 用户信息、运行时配置、提交状态 |
| 编辑器 | Monaco Editor | 0.4x | 在线编码 |
| 公式 | KaTeX + markdown-it | 最新稳定版 | 题面公式与 Markdown |
| 请求 | Axios | 1.x | 统一请求封装 |
| 网关 | Go + net/http（httputil.ReverseProxy） | Go 1.20+ | 静态资源、路由、预检、限流、WS 转发 |
| 中台 A | Go + Gin + sqlx | Go 1.20+ | 单体后端 |
| 中台 B | Spring Boot + MyBatis-Plus | Spring Boot 3.2+，JDK 17 | DDD 单体 |
| 中台 C | FastAPI + SQLAlchemy 2.x + Pydantic 2.x | Python 3.10+ | 异步单体 |
| 数据库 | MySQL | 8.0 | 业务库 `oj`、判题库 `oj_judge` |
| 缓存/队列 | Redis | 7.x | 缓存、Stream、限流、Pub/Sub |
| 引擎 | Go | Go 1.20+ | 调度、编译、执行、度量 |
| 隔离 | 容器 + cgroup v2 + seccomp | 运行时摘要锁定 | 资源与安全隔离 |

### 3.2 仓库结构

```text
ACM-OJ/
├── design.md                     # 本文
├── docs/
│   ├── api/                      # 由 OpenAPI 生成的 Redoc/Swagger HTML
│   └── review/                   # 评审记录、对照实验报告
├── packages/
│   ├── oj-common/                # 协议与常量，无业务逻辑
│   │   ├── proto/
│   │   │   ├── openapi.yaml      # 唯一接口契约
│   │   │   └── messages.md       # 队列消息契约
│   │   ├── constants/            # 状态、错误码、语言白名单、限制常量
│   │   ├── gen/                  # go/java/python/ts 生成物
│   │   └── scripts/              # 生成与新鲜度检查
│   ├── oj-gateway/
│   │   ├── cmd/
│   │   ├── internal/
│   │   ├── configs/
│   │   └── Dockerfile
│   ├── oj-judger/
│   │   ├── cmd/
│   │   ├── internal/
│   │   ├── sandbox/
│   │   ├── images/               # 五语言镜像构建文件
│   │   ├── testcases/            # 仅引擎自测数据
│   │   └── Dockerfile
│   ├── oj-go/
│   │   ├── cmd/
│   │   ├── internal/
│   │   │   ├── user/
│   │   │   ├── problem/
│   │   │   ├── submission/
│   │   │   ├── judge/
│   │   │   ├── notify/
│   │   │   ├── statistic/
│   │   │   ├── auth/
│   │   │   ├── db/
│   │   │   ├── queue/
│   │   │   └── repository/
│   │   ├── configs/
│   │   └── Dockerfile
│   ├── oj-spring/
│   │   ├── src/main/java/com/oj/
│   │   │   ├── user/
│   │   │   ├── problem/
│   │   │   ├── submission/
│   │   │   ├── judge/
│   │   │   ├── notify/
│   │   │   ├── statistic/
│   │   │   ├── auth/
│   │   │   ├── config/
│   │   │   ├── repository/
│   │   │   └── queue/
│   │   └── Dockerfile
│   ├── oj-fastapi/
│   │   ├── app/
│   │   │   ├── user/
│   │   │   ├── problem/
│   │   │   ├── submission/
│   │   │   ├── judge/
│   │   │   ├── notify/
│   │   │   ├── statistic/
│   │   │   ├── auth/
│   │   │   ├── db/
│   │   │   ├── queue/
│   │   │   └── schemas/
│   │   └── Dockerfile
│   └── oj-web/
│       ├── public/config.js      # 运行时配置
│       ├── src/
│       │   ├── api/
│       │   ├── assets/
│       │   ├── components/
│       │   ├── layouts/
│       │   ├── pages/
│       │   ├── router/
│       │   ├── store/
│       │   └── types/
│       └── vite.config.ts
├── deploy/
│   ├── compose/
│   │   ├── dev-all.yml
│   │   ├── dev-go.yml
│   │   ├── dev-spring.yml
│   │   └── dev-fastapi.yml
│   └── env/
├── scripts/
│   ├── contract-check.py
│   ├── bench/
│   ├── migrate/
│   └── dlq-replay.py
├── .github/
│   └── workflows/
│       ├── test-go.yml
│       ├── test-spring.yml
│       ├── test-fastapi.yml
│       └── contract-test.yml
├── .gitignore
└── README.md
```

`docs/api` 不存第二份 OpenAPI；它只放生成的可读文档。`packages/oj-common/proto/openapi.yaml` 是唯一源。

### 3.3 三套后端的模块映射

| 模块 | Go | Java | Python | 职责 |
|---|---|---|---|---|
| user | `internal/user` | `com.oj.user` | `app/user` | 注册、登录、令牌、个人信息 |
| problem | `internal/problem` | `com.oj.problem` | `app/problem` | 题面、限制、用例元信息、发布状态、标签 |
| submission | `internal/submission` | `com.oj.submission` | `app/submission` | 受理、快照、状态查询、记录、归档路由 |
| judge | `internal/judge` | `com.oj.judge` | `app/judge` | 结果消费、终态回写、巡检、补投 |
| notify | `internal/notify` | `com.oj.notify` | `app/notify` | WS 连接、票据、结果扇出 |
| statistic | `internal/statistic` | `com.oj.statistic` | `app/statistic` | 统计冗余、校准任务 |
| auth | `internal/auth` | `com.oj.auth` | `app/auth` | JWT、角色、接口拦截 |

领域边界映射为 user、problem、submission、judge 四域；notify、statistic、auth 为横切模块。数据访问层集中在 `db`、`repository`，不放各模块内部。

### 3.4 依赖规则

| 使用方 | 允许依赖 | 禁止依赖 | 原因 |
|---|---|---|---|
| `oj-common` | 标准库、代码生成工具 | 任何业务包、数据库驱动 | 地基不能反向依赖 |
| `oj-gateway` | `oj-common` | 数据库驱动、业务库、三套后端源码 | 网关只做入口与转发 |
| 三套后端 | `oj-common`、各自框架 | 彼此之间、前端源码、判题引擎源码 | 对照实验必须隔离 |
| `oj-judger` | `oj-common`、MySQL 只读驱动 | 业务库 `oj`、ORM、写权限、三套后端源码 | 引擎只读用例，不持有业务写权限 |
| `oj-web` | `oj-common` 生成的 TS 类型 | 后端源码、直连后端地址 | 前端只认网关 |
| `scripts` | 全部 | 无 | 工具可以跨层 |

### 3.5 契约生成

| 文件 | 位置 | 生产方式 | 消费方 |
|---|---|---|---|
| 接口规范 | `packages/oj-common/proto/openapi.yaml` | 手写并评审 | 三套后端、前端、校验脚本 |
| 消息结构 | `packages/oj-common/proto/messages.md` | 手写，与接口同批评审 | 业务后端、引擎 |
| 状态/错误码/限制 | `packages/oj-common/constants` | 手写，双语文注释 | 全部 |
| Go 类型 | `packages/oj-common/gen/go` | 由规范生成 | Go 后端、网关 |
| Java 模型 | `packages/oj-common/gen/java` | 由规范生成 | SpringBoot 后端 |
| Python 模型 | `packages/oj-common/gen/python` | 由规范生成 | FastAPI 后端 |
| 前端类型 | `packages/oj-common/gen/ts` | 由规范生成 | 前端 |

生成物进入版本库，保证克隆后无需先跑生成器即可编译。CI 检查“生成物是否与源文件一致”。

### 3.6 配置与环境变量

| 分组 | 变量 | 说明 |
|---|---|---|
| 数据库 | `DB_HOST`、`DB_PORT`、`DB_NAME=oj`、`DB_USER`、`DB_PASSWORD`、`DB_MAX_OPEN=30` | 业务库连接；单节点上限 20–30 |
| 只读库 | `DB_READ_HOST`、`DB_READ_USER`、`DB_READ_PASSWORD` | 题目/统计读副本；未配置时直接读主库 |
| 判题库 | `JUDGE_DB_HOST`、`JUDGE_DB_NAME=oj_judge`、`JUDGE_DB_USER=oj_engine_ro`、`JUDGE_DB_PASSWORD` | 仅引擎使用，只读 |
| Redis | `REDIS_ADDR`、`REDIS_PASSWORD`、`REDIS_DB_CACHE=0`、`REDIS_DB_QUEUE=1`、`REDIS_DB_LIMIT=2`、`REDIS_DB_PUBSUB=3` | 四个逻辑库分工固定 |
| 鉴权 | `JWT_SECRET`、`JWT_ACCESS_TTL=900`、`JWT_REFRESH_TTL=604800` | 访问令牌 15 分钟，刷新令牌 7 天 |
| 服务 | `PORT`、`LOG_LEVEL`、`BACKEND_TARGET=go` | 生产固定单一目标 |
| 编号 | `SNOWFLAKE_WORKER_ID` | 0–1023，三套后端与引擎实例不得重复 |
| 引擎 | `ENGINE_SLOTS=4`、`ENGINE_TASK_STREAMS`、`ENGINE_RESULT_STREAM`、`ENGINE_CONSUMER_GROUP` | 槽位与流配置 |
| 前端 | `public/config.js` 中的 `apiBase`、`backend`、`wsPath` | 运行时注入，不重新构建 |

密钥只引用环境变量，不写入代码、镜像或仓库。

### 3.7 关键常量

| 常量 | 值 | 说明 |
|---|---|---|
| 代码长度上限 | 64KB | 提交受理时校验 |
| 用例数量上限 | 100 | API-25 校验 |
| 单用例输入/输出上限 | 64KB | 每条 |
| 用例集总大小上限 | 8MB | 整体覆盖时校验 |
| 编译输出截断 | 8KB | 超出截断 |
| 运行输出上限 | 1MB | 超出截断并标记 |
| 单次判题总时长 | 60 秒 | 超限判超时，错误信息标注“总时长超限” |
| 单用例墙钟超时 | 题目时限 × 语言系数 | C/C++/Go 1.0，Java 2.0，Python 3.0 |
| 心跳间隔 / 过期 | 30 秒 / 90 秒 | 三次容错 |
| WS 票据有效期 | 60 秒 | 一次性 |
| 提交限流 | 每用户 1 次/秒 | 滑动窗口 |
| 每页条数 | 默认 20，最大 100 | 分页 |
| 热表驻留 | 30 天 | 之后归档 |

---

## 4. 数据模型与不变量

### 4.1 实体清单

| 编号 | 名称 | 类型 | 身份 | 生命周期 | 所属聚合 |
|---|---|---|---|---|---|
| E-01 | 用户 | 实体 | `id` 内部编号；`username` 业务身份 | 注册、正常、禁用、恢复；不物理删除 | 用户聚合 |
| E-02 | 题目 | 实体 | `id`；标题可重复 | 草稿、发布、下架、再发布；逻辑删除 | 题目聚合 |
| E-03 | 提交 | 实体 | `id` 内部编号；`public_id` 对外编号 | 排队、判题、终态；终态不可回退 | 提交聚合 |
| E-04 | 标签 | 实体 | 标签名唯一 | 创建、重命名、删除 | 标签聚合 |
| E-05 | 测试用例 | 实体 | `problem_id + case_version + case_no` | 创建、随版本生效、按引用清理 | 题目聚合 |
| E-06 | 收藏 | 关系实体 | `user_id + problem_id` | 创建、取消；可物理删除 | 跨用户与题目 |
| E-07 | 题目标签 | 关系实体 | `problem_id + tag_id` | 创建、解除；可物理删除 | 跨题目与标签 |
| V-01 | 判题结果 | 值对象 | 无独立身份 | 与提交终态同生同灭 | 提交聚合 |
| V-02 | 统计冗余 | 值对象 | 无独立身份 | 随事实重算 | 用户与题目聚合 |
| N-01 | 队列任务 | 非持久对象 | 无持久身份 | 入队、消费、确认、死信 | 不入模型 |

### 4.2 关系

| 编号 | 关系 | 两端 | 基数 | 强度 | 说明 |
|---|---|---|---|---|---|
| R-01 | 提交归属 | 用户、提交 | 一对多 | 聚合 | 提交引用用户，用户不持有提交集合 |
| R-02 | 提交针对 | 题目、提交 | 一对多 | 聚合 | 提交软引用题目，题目失效不影响提交 |
| R-03 | 题目包含用例 | 题目、用例 | 一对多 | 组合 | 用例不独立存在；清理按引用延迟执行 |
| R-04 | 收藏 | 用户、题目 | 多对多 | 关联 | 关系实体承载 |
| R-05 | 分类 | 题目、标签 | 多对多 | 聚合 | 标签独立存在 |
| R-06 | 做过 | 用户、题目 | 多对多 | 派生 | 由提交记录派生，不建表 |

### 4.3 数据库全局约定

- 业务 schema：`oj`；判题 schema：`oj_judge`；同一 MySQL 实例。
- 表名小写下划线、单数；字段名不带表名前缀；索引 `idx_`，唯一索引 `uk_`。
- 主键：除提交外自增 `BIGINT UNSIGNED`；提交 `id` 用 Snowflake，`public_id` 用 ULID。
- 时间：`DATETIME(3)`，服务端生成；对外 RFC3339 带时区。
- 字符集：`utf8mb4`；用户名排序规则不区分大小写与重音。
- 状态：`TINYINT UNSIGNED` 加注释，不用数据库枚举。
- 全库不建物理外键；引用完整性由应用层与唯一索引保证。
- 对外字段小驼峰，数据库下划线；转换只在数据访问层发生一次。
- 对外枚举用字符串，数据库存微整型。

**账号与授权**：

| 账号 | 权限 |
|---|---|
| `oj_app` | `oj.*` 全部 CRUD；`oj_judge.test_case` 仅 INSERT、DELETE；`oj_judge.test_case_meta` 视图仅 SELECT；无 `test_case` 的 SELECT、UPDATE |
| `oj_engine_ro` | `oj_judge.test_case` 仅 SELECT；无 `oj` 任何权限 |
| `oj_migrator` | 两个 schema 的 DDL、视图创建与迁移权限 |

`oj_app` 在同一个连接、同一个事务内可以同时写 `oj.problem` 与 `oj_judge.test_case`，但永远读不到用例正文。若未来把 `oj_judge` 拆到独立实例，改为 outbox + 补偿，不使用跨实例事务。

### 4.4 表结构

#### 4.4.1 用户表 `oj.user`

| 字段 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `username` | VARCHAR(32) | 否 | — | 唯一，不区分大小写，创建后不可修改 |
| `password_hash` | VARCHAR(100) | 否 | — | bcrypt cost 12，含盐；不存明文 |
| `role` | TINYINT UNSIGNED | 否 | 0 | 0 普通用户，1 管理员 |
| `status` | TINYINT UNSIGNED | 否 | 1 | 1 正常，2 禁用 |
| `token_version` | INT UNSIGNED | 否 | 1 | 递增即全部令牌失效 |
| `submit_count` | INT UNSIGNED | 否 | 0 | 派生：已判题提交数 |
| `solved_count` | INT UNSIGNED | 否 | 0 | 派生：去重通过题数 |
| `last_login_at` | DATETIME(3) | 是 | NULL | 最近登录 |
| `created_at` | DATETIME(3) | 否 | 当前 | 创建时间 |
| `updated_at` | DATETIME(3) | 否 | 当前 | 更新时间 |

用户名不可修改；昵称不承担标识职责，V1 不单独建昵称字段。

#### 4.4.2 题目表 `oj.problem`

| 字段 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `title` | VARCHAR(100) | 否 | — | 标题，可重复 |
| `difficulty` | TINYINT UNSIGNED | 否 | 1 | 1 简单，2 中等，3 困难 |
| `description` | MEDIUMTEXT | 否 | — | 题面 Markdown |
| `input_desc` | MEDIUMTEXT | 是 | NULL | 输入说明 |
| `output_desc` | MEDIUMTEXT | 是 | NULL | 输出说明 |
| `sample_input` | MEDIUMTEXT | 是 | NULL | 样例输入，仅供展示 |
| `sample_output` | MEDIUMTEXT | 是 | NULL | 样例输出，仅供展示 |
| `hint` | MEDIUMTEXT | 是 | NULL | 提示 |
| `time_limit_ms` | INT UNSIGNED | 否 | 1000 | 单用例时限 |
| `memory_limit_mb` | INT UNSIGNED | 否 | 256 | 内存限制 |
| `case_version` | INT UNSIGNED | 否 | 0 | 评测集版本，变更即递增 |
| `case_count` | INT UNSIGNED | 否 | 0 | 派生：当前版本用例数 |
| `case_bytes` | BIGINT UNSIGNED | 否 | 0 | 派生：当前版本用例总字节数 |
| `case_updated_at` | DATETIME(3) | 是 | NULL | 当前用例集最近一次覆盖时间 |
| `status` | TINYINT UNSIGNED | 否 | 0 | 0 草稿，1 发布，2 下架 |
| `version` | INT UNSIGNED | 否 | 1 | 乐观锁版本 |
| `submit_count` | INT UNSIGNED | 否 | 0 | 派生：累计提交数 |
| `accepted_count` | INT UNSIGNED | 否 | 0 | 派生：累计通过数 |
| `is_deleted` | TINYINT UNSIGNED | 否 | 0 | 逻辑删除标记 |
| `created_by` | BIGINT UNSIGNED | 否 | — | 创建管理员 |
| `created_at` | DATETIME(3) | 否 | 当前 | 创建时间 |
| `updated_at` | DATETIME(3) | 否 | 当前 | 更新时间 |

`case_count`、`case_bytes`、`case_updated_at` 在用例整体覆盖的同一事务内更新，供 API-26 与发布校验使用，不需要读取 `oj_judge`。

发布动作要求题面、输入说明、输出说明、难度、时间限制、内存限制、至少一条样例、至少一条评测用例全部具备；缺失时返回 30002，并在 `data.missingFields` 中逐项列出，不允许部分发布。

`version` 管并发编辑（乐观锁），`case_version` 管判题口径，两者作用不同，不能合并。

#### 4.4.3 标签表 `oj.tag`

| 字段 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `name` | VARCHAR(32) | 否 | — | 唯一 |
| `created_at` | DATETIME(3) | 否 | 当前 | 创建时间 |

#### 4.4.4 题目标签表 `oj.problem_tag`

| 字段 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `problem_id` | BIGINT UNSIGNED | 否 | — | 联合主键 |
| `tag_id` | BIGINT UNSIGNED | 否 | — | 联合主键 |
| `created_at` | DATETIME(3) | 否 | 当前 | 建立时间 |

#### 4.4.5 用例表 `oj_judge.test_case`

| 字段 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `problem_id` | BIGINT UNSIGNED | 否 | — | 所属题目 |
| `case_version` | INT UNSIGNED | 否 | — | 所属评测集版本 |
| `case_no` | INT UNSIGNED | 否 | — | 序号，同版本内唯一 |
| `input_data` | MEDIUMTEXT | 否 | — | 输入 |
| `output_data` | MEDIUMTEXT | 否 | — | 期望输出 |
| `created_at` | DATETIME(3) | 否 | 当前 | 创建时间 |

没有 `type`、没有样例行。样例只存 `problem.sample_input`、`problem.sample_output`。

元信息视图 `oj_judge.test_case_meta` 只暴露 `problem_id`、`case_version`、`case_no`、`input_bytes`、`output_bytes`、`created_at`，不包含正文。业务账号通过该视图完成版本盘点与清理判断，通过 `test_case` 完成 INSERT/DELETE，始终读不到正文。

#### 4.4.6 提交记录表 `oj.submit_record`

| 字段 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `id` | BIGINT UNSIGNED | 否 | — | 主键，Snowflake，内部引用 |
| `public_id` | CHAR(26) | 否 | — | ULID，对外展示，唯一 |
| `user_id` | BIGINT UNSIGNED | 否 | — | 提交者 |
| `problem_id` | BIGINT UNSIGNED | 否 | — | 题目 |
| `problem_title` | VARCHAR(100) | 否 | — | 快照：受理时题目标题 |
| `language` | VARCHAR(16) | 否 | — | 白名单内 |
| `code` | MEDIUMTEXT | 否 | — | 源代码，写入后只读 |
| `code_length` | INT UNSIGNED | 否 | — | 字符数 |
| `status` | TINYINT UNSIGNED | 否 | 0 | 0 排队，1 判题中，2 通过，3 答案错误，4 超时，5 内存超限，6 运行时异常，7 编译错误 |
| `time_limit_ms` | INT UNSIGNED | 否 | — | 快照：受理时题目时限 |
| `memory_limit_mb` | INT UNSIGNED | 否 | — | 快照：受理时内存限制 |
| `case_version` | INT UNSIGNED | 否 | — | 快照：受理时用例版本 |
| `case_count` | INT UNSIGNED | 否 | — | 快照：受理时用例数量 |
| `judge_time_ms` | INT UNSIGNED | 是 | NULL | 最大单用例耗时 |
| `judge_memory_kb` | INT UNSIGNED | 是 | NULL | 峰值内存 |
| `error_message` | VARCHAR(512) | 是 | NULL | 错误摘要，截断 |
| `detail_json` | MEDIUMTEXT | 是 | NULL | 逐用例摘要，最多 50 条 |
| `idempotency_key` | VARCHAR(64) | 否 | — | 与 `user_id` 联合唯一 |
| `judge_started_at` | DATETIME(3) | 是 | NULL | 开始判题 |
| `judge_finished_at` | DATETIME(3) | 是 | NULL | 判题结束 |
| `created_at` | DATETIME(3) | 否 | 当前 | 受理时间 |

`detail_json` 的元素只包含 `caseNo`、`status`、`timeMs`、`memoryKb`，不包含输入输出。

#### 4.4.7 提交归档表 `oj.submit_record_archive`

字段、类型与主表逐列一致。差异：

| 项目 | 主表 | 归档表 |
|---|---|---|
| 写入来源 | 受理 | 归档任务搬迁 |
| 读取来源 | 近 30 天 | 超期查询 |
| 幂等键索引 | `uk_submit_idem (user_id, idempotency_key)` | 普通索引，不建唯一 |
| `public_id` 索引 | 唯一 | 唯一 |
| 清理策略 | 不出库 | 按年冷备后清理 |

归档表保留 `public_id` 唯一索引，防止搬迁重复；不保留幂等唯一索引，避免批量插入维护成本。

#### 4.4.8 收藏表 `oj.problem_favorite`

| 字段 | 类型 | 空 | 默认 | 说明 |
|---|---|---|---|---|
| `user_id` | BIGINT UNSIGNED | 否 | — | 联合主键 |
| `problem_id` | BIGINT UNSIGNED | 否 | — | 联合主键 |
| `created_at` | DATETIME(3) | 否 | 当前 | 收藏时间 |

### 4.5 索引

| 索引名 | 表 | 列 | 类型 | 支撑场景 |
|---|---|---|---|---|
| PRIMARY | `user` | `id` | 主键 | 按主键访问 |
| `uk_user_username` | `user` | `username` | 唯一 | 登录、注册查重 |
| PRIMARY | `problem` | `id` | 主键 | 详情、判题取限制 |
| `idx_problem_status_diff` | `problem` | `status`, `difficulty` | 普通 | 列表筛选 |
| `idx_problem_deleted_status` | `problem` | `is_deleted`, `status`, `updated_at` | 普通 | 后台列表 |
| `idx_problem_updated` | `problem` | `updated_at` | 普通 | 后台排序 |
| `uk_tag_name` | `tag` | `name` | 唯一 | 标签去重 |
| PRIMARY | `problem_tag` | `problem_id`, `tag_id` | 联合主键 | 关系去重、按题查标签 |
| `idx_pt_tag` | `problem_tag` | `tag_id` | 普通 | 按标签查题目 |
| PRIMARY | `test_case` | `id` | 主键 | 内部访问 |
| `uk_case` | `test_case` | `problem_id`, `case_version`, `case_no` | 唯一 | 按版本取全量用例 |
| PRIMARY | `submit_record` | `id` | 主键 | 详情、内部定位 |
| `uk_submit_public` | `submit_record` | `public_id` | 唯一 | 对外详情、推送 |
| `uk_submit_idem` | `submit_record` | `user_id`, `idempotency_key` | 唯一 | 受理幂等 |
| `idx_submit_user_time` | `submit_record` | `user_id`, `created_at` | 普通 | 我的提交列表 |
| `idx_submit_problem_status` | `submit_record` | `problem_id`, `status` | 普通 | 题目通过率、题目提交 |
| `idx_submit_status_time` | `submit_record` | `status`, `created_at` | 普通 | 巡检、归档扫描 |
| `idx_submit_user_problem_status` | `submit_record` | `user_id`, `problem_id`, `status` | 普通 | 是否已通过、首 AC 判定 |
| PRIMARY | `submit_record_archive` | `id` | 主键 | 历史详情 |
| `uk_arch_public` | `submit_record_archive` | `public_id` | 唯一 | 历史详情 |
| `idx_arch_user_time` | `submit_record_archive` | `user_id`, `created_at` | 普通 | 历史记录查询 |
| PRIMARY | `problem_favorite` | `user_id`, `problem_id` | 联合主键 | 关系去重、我的收藏 |
| `idx_fav_problem` | `problem_favorite` | `problem_id` | 普通 | 题目收藏数 |

不建“按语言统计”等低频索引；低频报表允许扫描。

### 4.6 不变量

| 编号 | 不变量 | 涉及实体 | 落地方式 | 强度 |
|---|---|---|---|---|
| INV-01 | 用户名唯一且不可变 | 用户 | `uk_user_username`；无改名接口 | 硬 |
| INV-02 | 凭证或状态变更即全部令牌失效 | 用户 | 同事务递增 `token_version` | 硬 |
| INV-03 | 角色不可由用户自身修改 | 用户 | 接口层拒绝 `role` 参数 | 软 |
| INV-04 | 发布态必须内容完整 | 题目 | 发布前置校验，至少一条用例 | 软 |
| INV-05 | 用例版本单调递增 | 题目、用例 | 用例变更同事务递增 | 软 |
| INV-06 | 样例不进入评测集 | 题目、用例 | 样例只存 `problem`；`test_case` 无样例行 | 硬 |
| INV-07 | 判题口径以提交快照为准 | 提交 | 受理时写限制、版本、数量、标题 | 硬 |
| INV-08 | 幂等键在用户内唯一 | 提交 | `uk_submit_idem` | 硬 |
| INV-09 | 终态单向且不可覆盖 | 提交 | `WHERE status IN (0,1)` 条件更新 | 软 |
| INV-10 | 提交代码写入后只读 | 提交 | 无修改入口，管理员亦然 | 软 |
| INV-11 | 统计值可重算 | 用户、题目 | 派生列；每日校准 | 硬（结构支持） |
| INV-12 | 关系实体不承载业务状态 | 收藏、题目标签 | 联合主键 + 审计时间 | 硬 |
| INV-13 | 密码只存不可逆摘要 | 用户 | 只存 `password_hash`，无明文列 | 硬 |

### 4.7 生命周期与删除语义

| 实体 | 状态序列 | 触发方 | 可否回退 | 说明 |
|---|---|---|---|---|
| 用户 | 正常、禁用、恢复 | 管理员 | 可 | 禁用即令牌失效，数据不动 |
| 题目 | 草稿、发布、下架、再发布 | 管理员 | 可 | 逻辑删除独立标记 |
| 提交 | 排队、判题、六终态 | 系统 | 不可 | 终态单向 |
| 测试用例 | 创建、生效、删除 | 管理员/清理任务 | 不可 | 删除即移出评测集，历史不变 |
| 标签 | 创建、重命名、删除 | 管理员 | 部分可 | 删除解除关联，不删除题目 |
| 收藏 | 创建、取消 | 用户 | 可 | 取消即物理删除 |

| 操作 | 对关系的影响 | 对历史数据的影响 |
|---|---|---|
| 禁用用户 | 关系保留，令牌失效 | 提交与统计完整保留 |
| 下架题目 | 从检索与提交入口移除，关系保留 | 提交与结果完整保留 |
| 逻辑删除题目 | 用例保留至无在途引用后清理 | 提交仍可查，题面不可见 |
| 删除标签 | 解除全部题目标签关联 | 题目与统计不受影响 |
| 删除用例 | 从评测集移除，版本递增 | 历史判题结果不变 |
| 取消收藏 | 关系消失 | 无历史价值 |

管理员不可禁用自己，避免锁死后台；用户禁用可恢复，永不物理删除。

提交代码与判题结果写入后只读，不提供重新判题接口或按钮；用户认为判错时应重新提交，产生新记录，而不是修改旧记录。

### 4.8 并发、幂等与事务

**并发点**：

| 并发点 | 竞争资源 | 后果 | 防护 |
|---|---|---|---|
| 用户连续提交 | 同一条提交 | 重复创建任务 | 幂等键唯一索引 + 1 次/秒限流 |
| 同一任务重复消费 | 提交状态 | 终态被覆盖 | 条件更新，仅非终态可写 |
| 管理员并发编辑题目 | `problem.version` | 后写覆盖先写 | 版本号乐观锁 |
| 用例编辑与在途判题 | 评测集版本 | 前后半段依据不一致 | 全量取用例 + 版本校验 |
| 发布与用户提交 | 题目状态 | 提交到已下架题目 | 受理时快照并校验状态 |
| 计数并发累加 | 用户/题目计数 | 少加或重复加 | 行内原子加法，同事务 |
| 缓存删除与并发读 | 缓存值 | 旧值回填 | 先删缓存再更新，短过期兜底 |

**幂等点**：

| 幂等点 | 幂等键 | 重复原因 | 保障 |
|---|---|---|---|
| 提交受理 | `user_id + idempotency_key` | 网络重试、连点 | 唯一索引，冲突返回首次结果 |
| 终态回写 | `public_id + 终态` | 消息重投、重复执行 | 条件更新，已终态丢弃 |
| 补投 | `public_id + 补投次数` | 巡检重复扫描 | 次数上限，超限转死信 |
| 收藏 | `user_id + problem_id` | 重复点击 | 唯一约束，重复视为成功 |

**事务边界**：

| 场景 | 事务内 | 明确不允许在事务内 |
|---|---|---|
| 提交受理 | 插入记录、写入快照 | 投递队列、发送推送 |
| 终态回写 | 更新终态、更新两处计数 | 缓存重建、推送 |
| 用例导入 | 校验、递增版本、插入新版、更新元信息 | 任何外部调用；旧版本由清理任务按引用删除 |
| 发布题目 | 读取用例元信息、更新状态 | 缓存清理、通知 |
| 用户禁用 | 更新状态、递增令牌版本 | 逐条吊销历史令牌 |

### 4.9 用例版本与清理

- 用例集只能整体替换，禁止单条增删改。
- 每次替换：`problem.case_version + 1`，同时更新 `case_count`、`case_bytes`。
- 旧版本不立即删除，供在途提交按快照版本读取。
- 清理规则三条同时满足才删除：
  1. 不是当前最新版本；
  2. 没有任何非终态提交引用该版本；
  3. 该题目保留的版本数大于 2。
- 清理任务通过 `oj_judge.test_case_meta` 视图盘点版本与数量，查询 `oj.submit_record` 的非终态引用与 `oj.problem.case_version`，然后对 `oj_judge.test_case` 执行 DELETE，不需要读取正文。

### 4.10 归档与冷热路由

- 热表保留 30 天。每日任务把超期记录搬入归档表：先插入并校验行数，再删除主表行；中断后重跑，主键冲突则跳过并继续删除。
- 我的提交列表：先查主表；不足一页再查归档表，两段按 `(created_at, id)` 拼接。
- 提交详情：先查主表 `public_id`；未命中再查归档表。
- 管理端全量提交查询同理，对外不暴露存储位置。
- 幂等有效窗口等于热表驻留期 30 天；归档后的同键重试会被当作新提交，这是明确接受的口径。

### 4.11 统计口径

- 提交数、通过数只在终态写入时累加；排队与判题中不计入。因此“我的提交列表条数”可能比统计数多出最多一条在途提交，这是口径而非缺陷。
- `user.solved_count` 按去重题目计；同一题多次通过只算一次。终态回写时用 `user_id + problem_id + status=ACCEPTED` 查询是否已有通过记录，索引 `idx_submit_user_problem_status` 支撑；并发下极小概率重复累加由每日校准修正。
- 通过率分母是全部已判题提交，包含失败。
- 难度分布按题目当前难度归组，不按提交时难度。
- 每日校准任务重扫近 7 天终态记录，与冗余列比对，以事实为准修正；每月全量重建一次。

---

## 5. 接口契约与错误码

### 5.1 通用约定

- 统一前缀 `/api/v1`，版本号在路径中。
- 请求与响应 `application/json; charset=utf-8`。
- 对外字段小驼峰；数据库下划线；转换只在数据访问层。
- 时间使用 RFC3339 带时区，毫秒精度，例如 `2026-12-08T10:00:00.000+08:00`。
- 统一响应：

```json
{
  "code": 0,
  "message": "ok",
  "data": {},
  "traceId": "4f9c2a7d8e1b4c6f9a0d3e5f7b8c1d2e"
}
```

- 成功 `code=0`；失败 `data=null`，`message` 为可直接展示的中文。
- HTTP 状态码表达类别，业务码表达细因。

| HTTP | 用途 |
|---|---|
| 200 | 成功（含删除，`data:null`） |
| 202 | 提交已受理，判题未完成 |
| 400 | 参数/格式错误 |
| 401 | 未登录、令牌过期、令牌版本失效 |
| 403 | 账号禁用、无管理员权限 |
| 404 | 资源不存在或对当前用户不可见 |
| 409 | 状态冲突、版本冲突、名称冲突 |
| 429 | 请求过于频繁 |
| 500 | 未预期内部错误 |
| 503 | 判题/依赖服务不可用 |

- `traceId` 由网关生成，32 位十六进制；后端原样回传；内部调用缺失时后端生成。
- 鉴权：`Authorization: Bearer <accessToken>`；刷新令牌只用于 `/auth/refresh`；不使用 Cookie。
- 访问令牌 15 分钟，刷新令牌 7 天；令牌携带 `userId`、`role`、`tokenVersion`、`jti`、`exp`。改密或禁用同事务递增 `tokenVersion`，旧令牌全部失效；登出把 `jti` 写入 Redis 黑名单，TTL 等于剩余有效期。
- 分页：
  - 提交记录用游标：`cursor` 为 `(createdAt, id)` 的 Base64；响应 `nextCursor`；排序 `created_at DESC, id DESC`。
  - 题目、后台用户、收藏用偏移：`page` 从 1 开始，`pageSize` 默认 20、最大 100；越界返回空列表。
- 幂等：提交请求体必须带 `idempotencyKey`，1–64 字符；前端每次点击生成 UUID v4，重试复用；缺失返回 10005。
- 限流：提交接口每用户 1 次/秒；网关做按 IP 的基础设施限流；429 返回 `data.retryAfterMs`。

### 5.2 接口清单（34 个）

| 编号 | 方法 | 路径 | 说明 | 鉴权 | 场景 |
|---|---|---|---|---|---|
| API-01 | POST | `/api/v1/auth/register` | 注册 | 公开 | B-01 |
| API-02 | POST | `/api/v1/auth/login` | 登录 | 公开 | B-02 |
| API-03 | POST | `/api/v1/auth/refresh` | 刷新访问令牌 | 公开 | B-03 |
| API-04 | POST | `/api/v1/auth/logout` | 登出 | 登录 | B-04 |
| API-05 | PUT | `/api/v1/users/me/password` | 修改密码 | 登录 | B-05 |
| API-06 | GET | `/api/v1/users/me` | 当前用户信息 | 登录 | B-02 |
| API-07 | GET | `/api/v1/problems` | 题目列表与筛选；管理员可带 `status` 查草稿/下架 | 公开 | B-13 |
| API-08 | GET | `/api/v1/problems/{id}` | 题目详情；管理员可读非发布态 | 公开 | B-14 |
| API-09 | GET | `/api/v1/tags` | 标签列表 | 公开 | B-13 |
| API-10 | POST | `/api/v1/problems/{id}/favorite` | 收藏 | 登录 | B-15 |
| API-11 | DELETE | `/api/v1/problems/{id}/favorite` | 取消收藏 | 登录 | B-15 |
| API-12 | GET | `/api/v1/users/me/favorites` | 我的收藏 | 登录 | B-15 |
| API-13 | POST | `/api/v1/submissions` | 提交代码 | 登录 | B-16 |
| API-14 | GET | `/api/v1/submissions/{publicId}` | 提交详情 | 登录 | B-22 |
| API-15 | GET | `/api/v1/submissions` | 我的/某题/全量提交列表 | 登录 | B-22 |
| API-16 | POST | `/api/v1/ws/ticket` | 换取连接票据 | 登录 | B-20 |
| API-17 | GET | `/api/v1/ws` | 建立结果推送连接 | 票据 | B-20 |
| API-18 | GET | `/api/v1/users/me/stats` | 我的统计 | 登录 | B-23 |
| API-19 | GET | `/api/v1/stats/overview` | 平台概览 | 公开 | B-23 |
| API-20 | POST | `/api/v1/admin/problems` | 创建题目草稿 | 管理员 | B-07 |
| API-21 | PUT | `/api/v1/admin/problems/{id}` | 编辑题面与限制 | 管理员 | B-08 |
| API-22 | POST | `/api/v1/admin/problems/{id}/publish` | 发布 | 管理员 | B-10 |
| API-23 | POST | `/api/v1/admin/problems/{id}/unpublish` | 下架 | 管理员 | B-11 |
| API-24 | DELETE | `/api/v1/admin/problems/{id}` | 逻辑删除 | 管理员 | B-12 |
| API-25 | PUT | `/api/v1/admin/problems/{id}/testcases` | 全量覆盖用例 | 管理员 | B-09 |
| API-26 | GET | `/api/v1/admin/problems/{id}/testcases/meta` | 用例元信息 | 管理员 | B-09 |
| API-27 | GET | `/api/v1/admin/users` | 用户列表 | 管理员 | B-06 |
| API-28 | PUT | `/api/v1/admin/users/{id}/status` | 禁用与启用 | 管理员 | B-06 |
| API-29 | POST | `/api/v1/admin/tags` | 创建标签 | 管理员 | B-13 |
| API-30 | GET | `/api/v1/admin/submissions` | 全量提交查询 | 管理员 | B-22 |
| API-31 | GET | `/api/v1/admin/health` | 健康与积压 | 管理员 | B-21 |
| API-32 | GET | `/api/v1/admin/dlq` | 死信列表 | 管理员 | B-21 |
| API-33 | PUT | `/api/v1/admin/tags/{id}` | 重命名标签 | 管理员 | 标签维护 |
| API-34 | DELETE | `/api/v1/admin/tags/{id}` | 删除标签并解除关联 | 管理员 | 标签维护 |

分类计数：公开 7、登录 11、票据 1、管理员 15，合计 34。

### 5.3 关键接口

#### 5.3.1 提交 `POST /api/v1/submissions`

请求体只接受四个字段：

```json
{
  "problemId": 1001,
  "language": "cpp",
  "code": "#include <bits/stdc++.h>\nint main(){return 0;}",
  "idempotencyKey": "8f14e45f-ea4c-4b1c-9c2f-3d5a7b6c8d90"
}
```

- 不接受超时、内存、题目名称、用户标识。
- 语言必须在 `c`、`cpp`、`java`、`python`、`go` 内。
- 代码长度不超过 64KB。
- 成功返回 202：

```json
{
  "code": 0,
  "message": "accepted",
  "data": {
    "publicId": "01J8ZQ7K3M4N5P6Q7R8S9T0V1W",
    "status": "PENDING",
    "createdAt": "2026-12-08T10:00:00.000+08:00"
  },
  "traceId": "4f9c2a7d8e1b4c6f9a0d3e5f7b8c1d2e"
}
```

幂等冲突时：若首次记录属于当前用户，返回同一条 `publicId` 与当前状态；若属于他人，返回 30004。

#### 5.3.2 提交详情 `GET /api/v1/submissions/{publicId}`

- 非本人且非管理员返回 30001，不泄露存在性。
- 始终返回 `publicId`、`problemId`、`problemTitle`、`language`、`status`、`createdAt`；`problemTitle` 来自受理快照。
- 非终态不返回判题结果字段。
- 终态补齐 `judgeTimeMs`、`judgeMemoryKb`、`errorMessage`、`details`、`judgeStartedAt`、`judgeFinishedAt`。
- `details` 最多 50 条；超出返回 `detailsTruncated: true` 与汇总计数。
- 不缓存；管理员查看他人提交时写结构化审计日志。

#### 5.3.3 提交列表 `GET /api/v1/submissions`

查询参数：`problemId`、`status`、`language`、`from`、`to`、`cursor`、`pageSize`。非管理员强制注入 `userId=当前用户`，即使传了别人的 `userId` 也被覆盖。管理员可查全量。

#### 5.3.4 用例覆盖 `PUT /api/v1/admin/problems/{id}/testcases`

```json
{
  "cases": [
    {"caseNo": 1, "input": "1 2\n", "output": "3\n"},
    {"caseNo": 2, "input": "2 3\n", "output": "5\n"}
  ]
}
```

- 1–100 条；每条输入/输出不超过 64KB；总量不超过 8MB。
- 服务端校验后，在同一事务内：递增 `problem.case_version`、更新 `case_count`/`case_bytes`/`case_updated_at`、插入新版本。旧版本保留，由清理任务按引用删除。
- 成功返回新版本元信息 `{caseVersion, caseCount, caseBytes}`。
- 不返回任何用例正文。
- 失败时版本不变、内容不变。

#### 5.3.5 用例元信息 `GET /api/v1/admin/problems/{id}/testcases/meta`

```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "caseVersion": 7,
    "caseCount": 20,
    "caseBytes": 182340,
    "updatedAt": "2026-12-08T09:30:00.000+08:00"
  },
  "traceId": "..."
}
```

`updatedAt` 取自 `problem.case_updated_at`，表示当前用例集最近一次覆盖时间。没有 `type`，没有正文。

#### 5.3.6 推送票据与连接

- `POST /api/v1/ws/ticket` 返回 `{ticket, expiresIn: 60}`。
- `GET /api/v1/ws?ticket=...` 建立连接；票据一次性，使用后立即删除。
- 客户端订阅：`{"type":"subscribe","publicIds":["..."]}`。
- 服务端消息：`{"type":"result","publicId":"...","status":"ACCEPTED","judgeTimeMs":42,"judgeMemoryKb":18320}`。
- 心跳：服务端每 30 秒发 `{"type":"ping"}`，客户端回 `{"type":"pong"}`。

#### 5.3.7 标签维护

- `PUT /api/v1/admin/tags/{id}`：请求 `{name}`；重名返回 30005；成功后删除标签相关缓存。
- `DELETE /api/v1/admin/tags/{id}`：删除标签并解除全部 `problem_tag` 关联，不删除题目；返回 `data:null`。

#### 5.3.8 题目列表与详情的管理员行为

- `GET /api/v1/problems`：匿名与普通用户只能看到 `PUBLISHED` 且未删除的题目，传入 `status` 被忽略；管理员可以传 `status=DRAFT|PUBLISHED|UNPUBLISHED`，并看到未删除的对应数据。
- `GET /api/v1/problems/{id}`：匿名与普通用户对非 `PUBLISHED` 题目返回 30001；管理员可以读取草稿、下架题目，用于编辑。
- 管理员读取非发布题目不改变题目的公开状态，也不触发缓存写入；返回头带 `Cache-Control: no-store`。

### 5.4 错误码

| 码 | HTTP | 含义 | 触发场景 |
|---|---|---|---|
| 0 | 200/202 | 成功 | 所有成功响应 |
| 10001 | 400 | 参数缺失或格式错误 | 字段校验失败 |
| 10002 | 400 | 代码超长 | 超过 64KB |
| 10003 | 400 | 语言不支持 | 不在白名单 |
| 10004 | 429 | 请求过于频繁 | 一秒内重复提交 |
| 10005 | 400 | 幂等键缺失 | 提交未带键 |
| 10006 | 400 | 用例数量或体积不符合要求 | 0 条、超过 100 条、单条超过 64KB、总量超过 8MB |
| 20001 | 401 | 未登录或令牌过期 | 缺少或失效令牌 |
| 20002 | 401 | 令牌版本失效 | 改密或禁用后使用旧令牌 |
| 20003 | 401 | 用户名或密码错误 | 登录失败 |
| 20004 | 403 | 账号已禁用 | 禁用用户访问 |
| 20005 | 403 | 无管理员权限 | 普通用户访问后台接口 |
| 30001 | 404 | 资源不存在 | 编号无效、未发布、非本人提交 |
| 30002 | 409 | 状态不允许该操作 | 对下架题目提交、发布校验失败 |
| 30003 | 409 | 版本冲突 | 并发编辑同一题目 |
| 30004 | 409 | 幂等键归属他人 | 幂等键被他人占用 |
| 30005 | 409 | 名称已存在 | 用户名或标签名重复 |
| 40001 | 503 | 判题服务暂不可用 | 队列不可达 |
| 90001 | 500 | 服务内部错误 | 未预期异常 |

### 5.5 对外枚举

| 枚举 | 取值 |
|---|---|
| 提交状态 | `PENDING`、`JUDGING`、`ACCEPTED`、`WRONG_ANSWER`、`TIME_LIMIT_EXCEEDED`、`MEMORY_LIMIT_EXCEEDED`、`RUNTIME_ERROR`、`COMPILE_ERROR` |
| 提交状态数据库值 | 0–7，顺序同上 |
| 题目状态 | `DRAFT`、`PUBLISHED`、`UNPUBLISHED` |
| 难度 | `EASY`、`MEDIUM`、`HARD` |
| 用户角色 | `USER`、`ADMIN` |
| 用户状态 | `ACTIVE`、`DISABLED` |
| 语言 | `c`、`cpp`、`java`、`python`、`go` |

### 5.6 三栈等价性检查

| 检查项 | 要求 |
|---|---|
| 状态码与业务码 | 完全一致，含边界条件 |
| 排序稳定性 | 相同排序键与并列处理 |
| 分页边界 | 越界返回空，不报错 |
| 空值与缺省 | 统一返回 `null` 或统一省略，三套一致 |
| 时间格式 | 统一 RFC3339 带时区、毫秒 |
| 错误文案 | 同一业务码对应同一句中文 |
| 幂等冲突 | 一致返回首次结果 |
| 字段集合 | 严格一致，多一个字段也算不一致 |

### 5.7 契约变更流程

- 破坏性变更（删字段、改类型、改语义）必须双版本并存，至少保留一个迭代。
- 非破坏性变更（加可选字段）可以直接改规范，但必须当轮同步三套实现、前端类型与契约测试。
- 规范变更提交必须包含：规范改动、生成物更新、三套实现改动、契约测试通过。
- 生成物新鲜度检查失败即阻断合并。

---

## 6. 判题引擎与安全沙箱

### 6.1 组件

| 组件 | 职责 | 关键约束 |
|---|---|---|
| 调度器 | 从任务流拉取、按槽位分配、控制并发 | 槽位数 = 核数 / 2；单任务不得占两槽 |
| 容器池 | 预热并复用沙箱容器 | 预热数 = 槽位数；不跨用户复用；用完销毁重建 |
| 编译器 | 按语言选择命令与超时 | 编译超时 10 秒；输出截断 8KB |
| 执行器 | 逐用例运行、采集退出码与资源 | 单用例墙钟超时；输出上限 1MB |
| 度量器 | 读 cgroup v2 的 CPU 与内存计数 | 以 cgroup 计数为准，不采信程序自报 |
| 结果发布 | 组装判定并发布事件 | 只发状态与摘要，不发用例内容 |
| 心跳 | 执行中每 30 秒刷新 | 键 TTL 90 秒 |
| 用例读取 | 按题目与版本读取 `oj_judge.test_case` | 只读账号；全量一次取齐 |

### 6.2 执行流水线

| 阶段 | 动作 | 超时 | 失败映射 |
|---|---|---|---|
| 准备 | 创建容器、写入用例文件 | 3 秒 | 系统异常，置运行时异常并记录原因 |
| 编译 | 按语言执行编译命令 | 10 秒 | 编译错误，截断输出 |
| 运行 | 逐用例执行，采集退出码与资源 | 题目时限 × 语言系数 | 异常退出映射运行时异常，超时映射超时，超限映射内存超限 |
| 比对 | 输出与期望比对，忽略行尾空白与末尾空行 | 无 | 不一致映射答案错误 |
| 收尾 | 汇总最大耗时与峰值内存 | 无 | 无 |
| 发布 | 组装结果事件并发送 | 3 秒 | 发布失败重试三次后进死信 |

判定短路顺序：编译失败最优先；其后逐条用例，任一条命中即结束。整次判题墙钟上限 60 秒，超限判超时并标注“总时长超限”。

### 6.3 沙箱收紧

- 容器非 root（`nobody`），`no-new-privileges`，`cap-drop ALL`。
- 根文件系统只读；`/tmp` 使用受限 tmpfs；工作目录只挂载用例输入，只读。
- 禁网：`network=none`；禁止访问宿主机 Docker socket。
- seccomp 使用默认拒绝策略；禁止特权容器。
- cgroup v2：`cpu.max`、`memory.max`、`memory.swap.max=0`、`pids.max`、`io.max`。
- 文件大小、打开文件数、进程数设上限；输出超过 1MB 截断并标记。
- 容器镜像按摘要锁定；运行时与内核版本纳入发布清单。
- 每个任务独占容器；容器不跨用户复用；任务结束销毁重建。

### 6.4 用例读取与版本

1. 任务消息携带 `problemId`、`caseVersion`、`caseCount`。
2. 引擎用 `oj_engine_ro` 连接 `oj_judge` 的只读副本，按 `problem_id + case_version` 一次取齐全部用例。
3. 若返回为空或数量少于 `caseCount`，等待不超过 300ms 重试一次。
4. 仍不满足则改读主库；主库仍取不到，判为系统异常终态并告警，**不得降级用最新版本**。
5. 取到的用例集在本次判题期间不再变化；执行中途不逐条取。

### 6.5 任务生命周期与兜底

| 异常 | 判定依据 | 处理 |
|---|---|---|
| 投递丢失 | 记录为 PENDING，且不在 `judge:queued:<owner>` 集合 | 重新投递并累加补投次数；超过 3 次转死信 |
| 执行失联 | 记录为 JUDGING，且心跳键缺失或超过 90 秒未刷新 | 条件更新为 RUNTIME_ERROR，错误信息标注系统兜底；只兜底一次 |
| 结果丢失 | 结果流死信非零 | 告警并保留原始任务，运维脚本重放 |
| 消费确认失败 | 消息在 PEL 中超时未确认 | 消费组自动重投，配合幂等去重 |
| 队列积压 | 队尾预估等待超过阈值 | 告警并提示扩容，不触发补投 |

- 引擎在结果发布成功后才 ACK 任务；发布失败则消息留在 PEL，由其他消费者 `XAUTOCLAIM` 重投。
- 中台在终态写入成功后才 ACK 结果；重复结果由条件更新丢弃。
- 巡检只按“是否仍被持有”和“心跳是否存在”判死，不按排队时长判死。

### 6.6 语言镜像与命令

| 语言 | 镜像 | 编译/运行 |
|---|---|---|
| c | `oj-judge-c` | `gcc -O2 -std=c17 -o main main.c -lm`；`./main` |
| cpp | `oj-judge-cpp` | `g++ -O2 -std=c++17 -o main main.cpp`；`./main` |
| java | `oj-judge-java` | `javac Main.java`；`java -Xmx<memory>m Main` |
| python | `oj-judge-python` | `python3 -m py_compile main.py`；`python3 main.py` |
| go | `oj-judge-go` | `go build -o main main.go`；`./main` |

五个镜像共享最小基础层，各自只装必要工具链；镜像摘要写入发布清单。

### 6.7 引擎安全边界

- 引擎不连接 `oj` 业务库，不持有业务写权限。
- 用例正文只进入容器工作目录，不进入日志、结果消息、HTTP 响应。
- 错误信息截断到 512 字符，去除用例内容与宿主路径。
- 引擎自身以非 root 运行；容器运行时只读挂载。
- 判题镜像与运行时摘要锁定；内核补丁窗口固定。

---

## 7. 前端设计

### 7.1 技术栈与决策

采用 Vue 3 + Vite + TypeScript + Element Plus + Pinia + Axios + Monaco + KaTeX。纯 SPA，不做 SSR，不做 BFF。

| 决策点 | 结论 | 理由 |
|---|---|---|
| 渲染模式 | 纯 SPA | 内部平台，SEO 无价值；保持“前端—网关—后端”三段链路 |
| 后端访问 | 只访问网关，同源 | 免跨域、隐藏后端地址、切换只改配置 |
| 环境配置 | `public/config.js` 运行时注入 | 一套产物多环境部署 |
| 编辑器加载 | 动态导入 | 首屏体积可控 |
| 实时连接 | 应用级单例 composable | 连接数可控，订阅集中 |
| 状态管理 | Pinia | 用户、配置、提交流程 |
| 样式 | Element Plus + 少量自定义 | 后台表单表格现成组件 |

### 7.2 目录

```text
packages/oj-web/
├── public/
│   └── config.js
├── src/
│   ├── api/
│   │   ├── request.ts
│   │   ├── auth.ts
│   │   ├── problem.ts
│   │   ├── submission.ts
│   │   └── ws.ts
│   ├── assets/
│   ├── components/
│   │   ├── CodeEditor/
│   │   ├── ProblemCard/
│   │   ├── SubmissionTable/
│   │   └── common/
│   ├── layouts/
│   ├── pages/
│   │   ├── Home/
│   │   ├── ProblemList/
│   │   ├── ProblemDetail/
│   │   ├── SubmissionRecord/
│   │   ├── Admin/
│   │   └── Login/
│   ├── router/
│   ├── store/
│   ├── types/          # 由 OpenAPI 生成，不手写
│   └── main.ts
├── vite.config.ts
└── package.json
```

页面组件不得直接调用 Axios，必须经过 `api/`。切换后端标识、统一错误处理、令牌刷新都只在 `api/request.ts` 一处。

### 7.3 页面与路由

| 路由 | 页面 | 说明 |
|---|---|---|
| `/` | 首页 | 平台概览、公告、统计 |
| `/problems` | 题目列表 | 筛选、分页、标签 |
| `/problems/:id` | 题目详情 | 题面、样例、编辑器、提交 |
| `/submissions` | 我的提交 | 游标分页、状态筛选 |
| `/submissions/:publicId` | 提交详情 | 结果、耗时、内存、逐用例摘要 |
| `/favorites` | 我的收藏 | 偏移分页 |
| `/login` | 登录/注册 | 双令牌 |
| `/admin/problems` | 题目管理 | 草稿/发布/下架 |
| `/admin/problems/:id` | 题目编辑 | 题面、限制、标签、用例整体上传 |
| `/admin/users` | 用户管理 | 禁用/启用 |
| `/admin/tags` | 标签管理 | 创建、重命名、删除 |
| `/admin/submissions` | 全量提交 | 筛选、详情 |
| `/admin/health` | 健康与积压 | 队列、PEL、心跳、DLQ |

路由守卫区分普通用户与管理员；管理员页面懒加载。

### 7.4 API 层与后端切换

`public/config.js`：

```js
window.__OJ_CONFIG__ = {
  apiBase: "/api/v1",
  backend: "go",
  wsPath: "/api/v1/ws"
};
```

开发环境由 `vite.config.ts` 把 `/api` 代理到网关；生产由网关直接托管 `dist` 静态资源。

`api/request.ts`：

- `baseURL = window.__OJ_CONFIG__.apiBase`。
- 请求头附加 `Authorization`；开发/测试附加 `X-OJ-Backend`；生产不附加，由网关固定。
- 401 时用刷新令牌换一次访问令牌并重放原请求；刷新失败跳登录。
- 429 读取 `data.retryAfterMs`，页面显示倒计时。
- 业务码分段处理：认证段跳登录，权限段提示，资源段刷新页面，提交段保留输入。
- 不在这里做字段白名单裁剪；字段集合由后端契约与契约测试保证。

令牌存储：访问令牌只放内存；刷新令牌放 `sessionStorage`；不使用 Cookie。刷新令牌只用于 `/auth/refresh`。

### 7.5 WebSocket 单例与轮询

- `api/ws.ts` 维护应用级单例连接；多标签页各自独立。
- 先调票据接口，再用票据建连；连接建立后按 `publicId` 订阅。
- 断线重连三次；仍失败切轮询。
- 轮询间隔 3 秒；10 秒后放慢到 10 秒；终态或 5 分钟超时停止。
- 组件卸载时退订；没有订阅时关闭连接。

### 7.6 题面与编辑器

- 题面 Markdown 用 `markdown-it` 渲染，KaTeX 渲染公式；渲染前做 XSS 清洗。
- Monaco 动态导入，进入答题页才加载；语言模式随选择切换。
- 提交按钮点击时生成 `idempotencyKey`；重试复用同一个键。
- 提交后立即插入一条本地 PENDING 记录，收到推送或轮询后更新。

### 7.7 管理后台

- 题目列表支持 `DRAFT`、`PUBLISHED`、`UNPUBLISHED` 筛选；管理员通过 API-07 的 `status` 参数获取。
- 题目编辑使用 API-08 读取草稿/下架详情。
- 用例管理只显示 `caseVersion`、`caseCount`、`caseBytes`、`updatedAt`；编辑必须整体重新上传，不提供正文读取。
- 发布前前端做一次完整性提示，最终校验以后端为准。
- 标签管理支持创建、重命名、删除；删除提示“只解除关联，不删除题目”。

### 7.8 状态展示

| 状态 | 颜色 | 交互 |
|---|---|---|
| PENDING | 灰色 | 可轮询/等待推送 |
| JUDGING | 蓝色 | 可轮询/等待推送 |
| ACCEPTED | 绿色 | 展示耗时、内存 |
| WRONG_ANSWER | 红色 | 展示首个失败用例摘要 |
| TIME_LIMIT_EXCEEDED | 橙色 | 展示耗时 |
| MEMORY_LIMIT_EXCEEDED | 橙色 | 展示峰值内存 |
| RUNTIME_ERROR | 紫色 | 展示错误摘要 |
| COMPILE_ERROR | 紫色 | 展示编译错误摘要 |

---

## 8. 部署与容量基线

### 8.1 环境

| 环境 | 用途 | 后端 |
|---|---|---|
| dev | 本地开发 | 三套可同时运行，网关按 `X-OJ-Backend` 分流 |
| test/bench | 契约测试、对照实验 | 每轮只启用一个后端消费者，独立数据库快照 |
| prod | 内部使用 | 固定一个 `BACKEND_TARGET`，其余后端不接收流量 |

### 8.2 部署拓扑

| 部署单元 | 实例数 | 规格 | 说明 |
|---|---|---|---|
| 网关/反向代理 | 2 | 2 核 4G | TLS、静态资源、路由、限流、WS 升级 |
| 业务后端 | 2 | 4 核 8G | 只部署当前启用的那一套；三套对照时分别部署 |
| 判题引擎 | 3（基线） | 8 核 16G | 每节点 4 槽；持续超过 4 次/秒时扩到 4 节点 |
| MySQL | 1 主 1 从 | 4 核 16G，SSD | 主库写入，从库供用例与查询 |
| Redis | 1 主 1 从 | 4 核 8G | 队列库禁淘汰；AOF 每秒同步 |

前端不单独占节点，`dist` 由网关托管。开发环境可全部压到一台机器，但引擎必须独立容器运行。

### 8.3 容量计算

- 日活 300 人，人均 20 次，日提交 6000 次；年约 219 万条。
- 晚间集中 2 小时占 40%，即 2400 次，平均 0.33 次/秒。
- 下课集中按 10 倍峰值，约 3–5 次/秒。
- 平均判题时长按语言加权约 3 秒。
- 12 槽 / 3 秒 = 4 次/秒持续处理能力。
- 5 次/秒持续 10 分钟：到达 3000 条，期间处理 2400 条，积压 600 条，约 2.5 分钟消化，整体约 12.5 分钟完成。
- 持续超过 4 次/秒时扩到 4 节点 16 槽，处理能力约 5.3 次/秒。
- 接口层验收目标：50 次/秒持续 1 分钟，P95 ≤ 200ms；这是接口能力，不是判题实时吞吐。

| 项目 | 数值 | 说明 |
|---|---|---|
| 日提交 | 6000 | 基线 |
| 年提交 | 约 219 万 | 6000 × 365 |
| 30 天热表 | 18 万 | 按 20 万上限设计 |
| 热表单行 | 平均 5–8KB | 代码为主 |
| 归档年增 | 约 219 万 | 冷备后按年清理 |
| 引擎基线 | 3 节点 × 4 槽 | 12 槽 |
| 引擎扩容 | 4 节点 × 4 槽 | 16 槽 |
| 判题持续吞吐 | 4 次/秒 | 12 槽 / 3 秒 |
| 判题扩容吞吐 | 约 5.3 次/秒 | 16 槽 / 3 秒 |

### 8.4 数据库与 Redis 参数

| 项 | 设置 | 理由 |
|---|---|---|
| MySQL 隔离级别 | READ COMMITTED | 降低并发提交锁等待 |
| 慢查询阈值 | 200ms | 对齐 P95 目标 |
| 连接池 | 单节点 20–30 | 防止扩容连满 |
| Redis 逻辑库 | 缓存 0、队列 1、限流 2、订阅 3 | 用途隔离 |
| 队列库淘汰 | 不淘汰 | 避免任务被静默淘汰 |
| 持久化 | AOF 每秒同步 + 周期快照 | 队列可重放，秒级丢失由巡检兜底 |
| 缓存库淘汰 | allkeys-lru | 缓存可回源 |

### 8.5 发布与回滚

发布顺序：数据库迁移 → 业务后端 → 判题引擎 → 前端静态资源。  
回滚顺序：前端 → 引擎 → 后端 → 数据库迁移（仅回滚不破坏数据的版本）。

迁移脚本入库、版本化、可重放；禁止手工改库。删除字段分三步：停止写入、观察一个发布周期、再删除。

### 8.6 监控与告警

| 指标 | 告警阈值 |
|---|---|
| 队列 PEL 最老消息 | > 60 秒 |
| 队尾预估等待 | > 10 分钟 |
| 心跳缺失数 | > 0 |
| 死信数量 | > 0 |
| 接口 P95 | > 200ms 持续 5 分钟 |
| 5xx 比例 | > 1% 持续 5 分钟 |
| Redis 内存 | > 80% |
| 队列库 evictions | > 0 |
| MySQL 主从延迟 | > 1 秒 |
| 引擎槽位占用 | > 90% 持续 10 分钟 |

### 8.7 非功能目标映射

| 目标 | 架构落点 |
|---|---|
| 接口 P95 ≤ 200ms | 读缓存、写只落一库、判题不同步 |
| 终态推送 ≤ 1 秒 | 引擎事件直达、中台消费即推 |
| 任务不丢 | 落库为事实源、队列可重放、按持有状态与心跳判死 |
| 终态不重复 | 条件更新 + 幂等唯一索引 |
| 隔离可控 | 容器二次收紧、单任务单配额、60 秒护栏 |
| 三端等价 | 契约单一来源、共享 DDL、契约测试 |
| 用例不泄露 | 独立 schema、非对称授权、响应与日志过滤 |
| 可追溯 | `traceId` 贯穿受理、投递、执行、回写 |

---

## 9. 契约测试与对照实验

### 9.1 契约测试范围

- 以 `packages/oj-common/proto/openapi.yaml` 为唯一源，生成三套接口骨架/类型与测试用例。
- 三套后端启动后，通过网关以 `X-OJ-Backend` 分别打同一组请求。
- 比对：HTTP 状态码、业务码、字段集合、字段类型、排序、分页边界、空值、时间格式、错误文案、幂等行为。
- 字段集合严格比对：多一个字段也算不一致。
- 忽略：`traceId` 具体值、时间戳具体值、生成的 ID 具体值；但检查格式与类型。

### 9.2 测试矩阵

| 类别 | 用例 |
|---|---|
| 正常路径 | 注册、登录、刷新、题目列表/详情、提交、详情、列表、收藏、统计、管理 CRUD |
| 认证失败 | 缺令牌、过期、令牌版本失效、禁用用户、普通用户访问后台 |
| 业务失败 | 题目不存在、下架提交、代码超长、语言不支持、幂等键缺失/归属他人、重复用户名/标签 |
| 边界值 | 分页越界、pageSize 上限、代码 64KB、用例 100 条、单条 64KB、用例 0 条 |
| 权限 | 非本人提交返回 30001；管理员可查；非管理员强制注入 userId |
| 用例安全 | 所有响应、错误、日志中不出现用例输入/输出；API-25/26 不出现 `type` 字段 |
| 状态 | 终态不可由接口写入；重复结果不覆盖终态 |
| 幂等 | 同键重试返回首次结果；不同用户同键返回 30004 |
| 标签 | 创建、重命名、删除解除关联、重名冲突 |

### 9.3 对照实验流程

1. **准备**：用同一 DDL 创建独立实验库快照，导入同一份用户、题目、标签、用例数据；确认上一轮任务流、结果流与死信已清空。
2. **切换**：网关固定一个后端；只启用该后端的任务消费者与结果消费者。
3. **预热**：60 秒低速率请求，等待 JIT、连接池、缓存稳定。
4. **压测**：同一组请求体、同一并发曲线，分别跑 3 次/秒与 5 次/秒各 5 分钟。
5. **采集**：HTTP P50/P95/P99、RPS、错误率、CPU、内存、GC（Java）、事件循环延迟（Python）、判题吞吐、队列等待、数据库连接数。
6. **归档**：每轮生成报告，记录 commit、镜像摘要、配置、数据规模、结果与异常。

### 9.4 报告模板

```text
实验编号：
日期：
后端：go | spring | fastapi
commit：
镜像摘要：
数据库快照：
数据规模：用户数 / 题目数 / 用例数 / 提交数
压测参数：速率、并发、时长
结果：P50 / P95 / P99、RPS、错误率、判题吞吐、队列等待
资源：CPU、内存、GC/事件循环、DB 连接
异常与观察：
结论：
```

### 9.5 CI 卡点

| 卡点 | 触发 | 失败后果 |
|---|---|---|
| 代码风格与静态检查 | 任一子项目变更 | 阻断合并 |
| 单元测试 | 对应子项目变更 | 阻断合并 |
| 生成物新鲜度 | `oj-common` 或 OpenAPI 变更 | 阻断合并 |
| 契约一致性 | 三套后端任一变更 | 阻断合并 |
| 迁移脚本可重放 | `scripts/migrate` 变更 | 阻断合并 |
| 安全扫描 | 引擎、依赖变更 | 阻断合并 |
| 镜像摘要锁定 | 发布 | 阻断发布 |

### 9.6 验收清单

- [ ] 34 个接口三套全部通过契约测试。
- [ ] 一条提交从 202 到终态全链路跑通。
- [ ] 重复提交不产生第二条任务；同键重试返回首次结果。
- [ ] 并发回写不覆盖终态。
- [ ] 用例正文不出现在任何 HTTP 响应、错误信息、日志中。
- [ ] 非本人提交返回 30001；管理员可查并留审计日志。
- [ ] 用例版本不符时重试/读主，取不到不降级。
- [ ] 单次判题 60 秒护栏生效。
- [ ] 接口 P95 ≤ 200ms；终态推送 ≤ 1 秒。
- [ ] 队列 PEL、心跳、死信告警可用。
- [ ] 三套对照实验报告完成并归档。

---

## 10. 实施路线

| 阶段 | 目标 | 交付物 | 通过标准 |
|---|---|---|---|
| M0 | 决策冻结 | 本文、OpenAPI 初稿、DDL 初稿、仓库骨架 | C1–C8 与补充修正全部落地，文档自洽 |
| M1 | 契约与数据底座 | `oj-common`、迁移脚本、compose、CI 骨架 | OpenAPI lint 通过；DDL 可重放；生成物可编译 |
| M2 | Go 垂直切片 | 网关 + Go 后端 + 假引擎 + 提交/详情/推送 | 提交到终态全链路跑通；幂等与终态条件更新通过 |
| M3 | 判题引擎 | 沙箱、五语言镜像、心跳、巡检、DLQ | 安全清单通过；60 秒护栏；用例零泄露 |
| M4 | 三栈等价 | SpringBoot、FastAPI 全量接口 | 契约测试三套全绿 |
| M5 | 前端 | 用户端 + 管理后台 | 三后端界面一致；WS/轮询可用；无直接 Axios |
| M6 | 对照实验 | 压测脚本、报告 | P95、推送、吞吐、资源指标达标并归档 |
| M7 | 交付 | 部署、监控、运维手册 | 发布/回滚演练通过 |

---

## 附录 A 不变量与场景映射

| 场景 | 守护的不变量 |
|---|---|
| B-01 注册 | INV-01、INV-13 |
| B-05 修改密码 | INV-02、INV-13 |
| B-06 禁用/启用 | INV-02、INV-03 |
| B-09 维护用例 | INV-05 |
| B-10 发布题目 | INV-04、INV-05 |
| B-15 收藏 | INV-12 |
| B-16 提交受理 | INV-07、INV-08 |
| B-17 调度、B-19 回写 | INV-09 |
| B-18 执行 | INV-06 |
| B-19 回写、B-23 统计 | INV-11 |
| 接口评审 | INV-10（无修改入口） |

## 附录 B 源文档条款落点

| 源文档主题 | 本文位置 |
|---|---|
| 项目定位、三后端等价 | 第 1 章 |
| 分层架构、判题链路、推送、缓存 | 第 2 章 |
| 技术栈、目录、依赖、配置 | 第 3 章 |
| 实体、关系、表、不变量、并发 | 第 4 章 |
| 接口、错误码、分页、鉴权 | 第 5 章 |
| 判题引擎、沙箱、用例版本 | 第 6 章 |
| 前端技术栈与页面 | 第 7 章 |
| 部署、容量、监控、非功能 | 第 8 章 |
| 契约测试、对照实验 | 第 9 章 |
| 实施顺序 | 第 10 章 |

---

**定案说明**：本文是 V1.0 实施基线。任何与两份源文档不一致之处，以本文第 0 章裁决为准；后续如需变更，先改本文并记录修订，再改实现。
