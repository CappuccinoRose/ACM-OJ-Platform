# ACM-OJ

面向内部算法训练的在线判题平台。V1 用同一份业务契约验证三套等价后端：
Go + Gin 单体、SpringBoot DDD 单体、FastAPI 异步单体；判题引擎只做一份。

**唯一口径：** [docs/design.md](docs/design.md)。任何实现与本文冲突之处，以 design.md 第 0 章裁决为准。

## 当前进度（M4 三栈等价）

已完成：

- monorepo 骨架与子项目边界；
- OpenAPI 3.1 唯一契约（34 个接口）：`packages/oj-common/proto/openapi.yaml`；
- 队列消息契约与共享常量（状态、错误码、语言、限制、队列名）；
- 8 张表 DDL、`oj_judge.test_case_meta` 元信息视图、非对称授权模板；
- 可重放迁移执行器与迁移校验脚本；
- 开发 compose（全栈 / Go / Spring / FastAPI）；
- CI 骨架（契约、迁移重放、三套后端编译、三栈契约逐项比对）；
- M3 判题引擎：调度器与容器池、五语言编译镜像、cgroup v2 度量、
  seccomp/非 root/只读根/禁网/rlimit 沙箱约束、60 秒总时长护栏、
  心跳与结果死信、按 `case_version` 读取只读副本/主库兜底；
- M4 三栈等价：SpringBoot 与 FastAPI 实现全部 34 个接口，与 Go 共用同一份
  OpenAPI、DDL、错误码与常量；`scripts/contract-test.py` 覆盖正常、业务失败、
  边界三类共 134 个场景，逐项比对状态码、业务码、字段集合与类型、排序、
  分页、空值、时间格式与错误文案，三套记录完全一致；
- 判题引擎已在真实 MySQL 8.0 + Redis 7 + Docker Desktop 沙箱下端到端跑通
  （`scripts/engine-e2e.py`）。

尚未实现（按 design.md 第 10 章推进）：前端页面、压测与交付。

## 目录

```text
ACM-OJ/
├── design.md                  # 设计基线（唯一口径）
├── docs/api/                  # 由 OpenAPI 生成的可读文档，不存第二份规范
├── packages/
│   ├── oj-common/             # 契约、常量、生成物
│   │   ├── proto/openapi.yaml # 唯一接口契约
│   │   ├── proto/messages.md  # 队列消息契约
│   │   ├── constants/         # 枚举、错误码、限制、队列名
│   │   └── gen/               # go/java/python/ts 生成物（M1 接入生成器）
│   ├── oj-gateway/            # 独立 Go 网关
│   ├── oj-judger/             # 判题引擎（M3）
│   ├── oj-go/                 # Gin 单体
│   ├── oj-spring/             # SpringBoot DDD 单体
│   ├── oj-fastapi/            # FastAPI 异步单体
│   └── oj-web/                # Vue 3 + Vite SPA
├── deploy/compose/            # 开发 compose 四件套
├── scripts/                   # 契约检查、迁移、基准、死信重放
└── .github/workflows/         # CI 骨架
```

依赖规则：三套后端互不引用；网关、引擎、前端不依赖业务后端源码；`oj-common` 不反向依赖业务包。

## 快速开始

### 启动单后端（推荐）

```bash
docker compose -f deploy/compose/dev-go.yml up --build
# 或 dev-spring.yml / dev-fastapi.yml / dev-all.yml
```

- 前端（Vite）：http://localhost:5173
- 网关：http://localhost:8080
- MySQL：localhost:3306，Redis：localhost:6379
- 迁移容器启动时自动建库建表，并创建 `oj_app`、`oj_engine_ro`、`oj_migrator` 账号。

默认密码只用于本地开发，见 `deploy/env/.env.example`。生产必须注入真实密钥，不得写入仓库。

### 本地只跑数据库与迁移

```bash
docker compose -f deploy/compose/dev-go.yml up -d mysql redis
python -m pip install -r scripts/migrate/requirements.txt

$env:MIGRATE_DB_HOST="127.0.0.1"
$env:MIGRATE_DB_USER="root"
$env:MIGRATE_DB_PASSWORD="dev_root_password"
$env:OJ_APP_DB_PASSWORD="dev_app_password"
$env:OJ_ENGINE_DB_PASSWORD="dev_engine_password"
$env:OJ_MIGRATOR_DB_PASSWORD="dev_migrator_password"

python scripts/migrate/run.py --apply-grants
python scripts/migrate/run.py --status
python scripts/migrate/verify.py
```

### 契约检查

```bash
python -m pip install -r scripts/requirements.txt
python scripts/contract-check.py
```

检查项：OpenAPI 必须为 3.1.x、正好 34 个接口、`API-01..API-34` 唯一、
`$ref` 可解析、禁止 `nullable`、枚举与错误码和 `constants.yaml` 一致。

### 三栈契约测试

先启动真实 MySQL 与 Redis 并执行迁移，然后在仓库根目录一条命令：

```bash
python -m pip install -r scripts/requirements.txt
python -m pip install -r packages/oj-fastapi/requirements.txt
python scripts/contract-test.py
```

脚本会启动 `oj-gateway`，三套后端依次启动后，所有请求统一经网关并按
`X-OJ-Backend` 分流；三套共用同一份数据库快照与种子数据，
每轮前重置业务库/判题库与 Redis；对 134 个正常、业务失败、边界场景严格比对
HTTP 状态、业务码、字段集合（多一个字段也算不一致）、类型、排序、分页、空值、
时间格式与错误文案。任一不一致即失败。动态值（traceId、令牌、ULID、游标、时间）
在比对前归一化，但格式与类型必须校验。数据库连接可用
`CONTRACT_DB_HOST/PORT/USER/PASSWORD`、`CONTRACT_REDIS_HOST/PORT` 覆盖。

### 判题引擎真实环境端到端

```bash
python scripts/engine-e2e.py
```

前置：Docker Desktop（Linux 容器）、容器 `oj-mysql-dd`（3307）与 `oj-redis-dd`（6379）、
已执行迁移。脚本会提交 Python 代码，经队列交给引擎容器，在 Docker 沙箱内执行并
回写结果，校验用例结果、cgroup 内存峰值、用户/题目/概览计数、PEL 与心跳清理。

## 数据底座

- 业务 schema `oj`：`user`、`problem`、`tag`、`problem_tag`、`submit_record`、
  `submit_record_archive`、`problem_favorite`；
- 判题 schema `oj_judge`：`test_case` 与只读元信息视图 `test_case_meta`；
- 迁移记录表固定在 `oj_judge.schema_migration`，业务账号无法访问；
- 用例正文非对称授权：`oj_app` 对 `test_case` 仅 INSERT/DELETE，另有
  `problem_id`、`case_version` 两列的只读权限用于按版本清理，正文列不可读；
  `oj_engine_ro` 只能 SELECT `test_case`，无业务库权限；
- 迁移文件只增不改；修改已应用文件会被校验和拦截。

## 关键约定

- 前端纯 SPA，浏览器只访问网关；开发由 Vite 代理 `/api`；
- 网关开发/测试接受 `X-OJ-Backend`，生产忽略并固定 `BACKEND_TARGET`；
- 提交内部主键 Snowflake，对外 ULID；API/WS/日志不出现内部提交编号；
- 删除成功统一 `200 + data:null`；
- 用例接口没有 `type` 字段，也不返回正文；
- 时间统一 RFC3339 带时区、毫秒。
