-- 0001_init_schema.sql
-- ACM-OJ V1 初始结构：业务 schema `oj` 与判题 schema `oj_judge`。
-- 与 design.md §4.4 / §4.5 逐列对应；全库不建物理外键。
-- 本文件可重复执行（CREATE ... IF NOT EXISTS），由 scripts/migrate/run.py 记录版本与校验和。
-- 注意：MySQL DDL 隐式提交，迁移失败时需人工确认半成品结构后再重跑。

CREATE DATABASE IF NOT EXISTS `oj`
  DEFAULT CHARACTER SET utf8mb4
  COLLATE utf8mb4_0900_ai_ci;

CREATE DATABASE IF NOT EXISTS `oj_judge`
  DEFAULT CHARACTER SET utf8mb4
  COLLATE utf8mb4_0900_ai_ci;

USE `oj`;

-- 4.4.1 用户表
CREATE TABLE IF NOT EXISTS `user` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `username` VARCHAR(32) NOT NULL COMMENT '唯一，不区分大小写与重音，创建后不可修改',
  `password_hash` VARCHAR(100) NOT NULL COMMENT 'bcrypt cost 12，含盐，不存明文',
  `role` TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 普通用户，1 管理员',
  `status` TINYINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '1 正常，2 禁用',
  `token_version` INT UNSIGNED NOT NULL DEFAULT 1 COMMENT '递增即全部令牌失效',
  `submit_count` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '派生：已判题提交数',
  `solved_count` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '派生：去重通过题数',
  `last_login_at` DATETIME(3) NULL DEFAULT NULL COMMENT '最近登录',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间',
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_username` (`username`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_0900_ai_ci
  COMMENT = '用户';

-- 4.4.2 题目表
CREATE TABLE IF NOT EXISTS `problem` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `title` VARCHAR(100) NOT NULL COMMENT '标题，可重复',
  `difficulty` TINYINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '1 简单，2 中等，3 困难',
  `description` MEDIUMTEXT NOT NULL COMMENT '题面 Markdown',
  `input_desc` MEDIUMTEXT NULL COMMENT '输入说明',
  `output_desc` MEDIUMTEXT NULL COMMENT '输出说明',
  `sample_input` MEDIUMTEXT NULL COMMENT '样例输入，仅供展示',
  `sample_output` MEDIUMTEXT NULL COMMENT '样例输出，仅供展示',
  `hint` MEDIUMTEXT NULL COMMENT '提示',
  `time_limit_ms` INT UNSIGNED NOT NULL DEFAULT 1000 COMMENT '单用例时限',
  `memory_limit_mb` INT UNSIGNED NOT NULL DEFAULT 256 COMMENT '内存限制',
  `case_version` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '评测集版本，变更即递增',
  `case_count` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '派生：当前版本用例数',
  `case_bytes` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '派生：当前版本用例总字节数',
  `case_updated_at` DATETIME(3) NULL DEFAULT NULL COMMENT '当前用例集最近一次覆盖时间',
  `status` TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 草稿，1 发布，2 下架',
  `version` INT UNSIGNED NOT NULL DEFAULT 1 COMMENT '乐观锁版本',
  `submit_count` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '派生：累计提交数',
  `accepted_count` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '派生：累计通过数',
  `is_deleted` TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '逻辑删除标记',
  `created_by` BIGINT UNSIGNED NOT NULL COMMENT '创建管理员',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间',
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '更新时间',
  PRIMARY KEY (`id`),
  KEY `idx_problem_status_diff` (`status`, `difficulty`),
  KEY `idx_problem_deleted_status` (`is_deleted`, `status`, `updated_at`),
  KEY `idx_problem_updated` (`updated_at`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_0900_ai_ci
  COMMENT = '题目';

-- 4.4.3 标签表
CREATE TABLE IF NOT EXISTS `tag` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `name` VARCHAR(32) NOT NULL COMMENT '唯一',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tag_name` (`name`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_0900_ai_ci
  COMMENT = '标签';

-- 4.4.4 题目标签表
CREATE TABLE IF NOT EXISTS `problem_tag` (
  `problem_id` BIGINT UNSIGNED NOT NULL COMMENT '题目编号',
  `tag_id` BIGINT UNSIGNED NOT NULL COMMENT '标签编号',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '建立时间',
  PRIMARY KEY (`problem_id`, `tag_id`),
  KEY `idx_pt_tag` (`tag_id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_0900_ai_ci
  COMMENT = '题目标签关系';

-- 4.4.6 提交记录表（热表，近 30 天）
CREATE TABLE IF NOT EXISTS `submit_record` (
  `id` BIGINT UNSIGNED NOT NULL COMMENT '主键，Snowflake，内部引用',
  `public_id` CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT 'ULID，对外展示，唯一',
  `user_id` BIGINT UNSIGNED NOT NULL COMMENT '提交者',
  `problem_id` BIGINT UNSIGNED NOT NULL COMMENT '题目',
  `problem_title` VARCHAR(100) NOT NULL COMMENT '快照：受理时题目标题',
  `language` VARCHAR(16) NOT NULL COMMENT '白名单内',
  `code` MEDIUMTEXT NOT NULL COMMENT '源代码，写入后只读',
  `code_length` INT UNSIGNED NOT NULL COMMENT '字符数',
  `status` TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 排队，1 判题中，2 通过，3 答案错误，4 超时，5 内存超限，6 运行时异常，7 编译错误',
  `time_limit_ms` INT UNSIGNED NOT NULL COMMENT '快照：受理时题目时限',
  `memory_limit_mb` INT UNSIGNED NOT NULL COMMENT '快照：受理时内存限制',
  `case_version` INT UNSIGNED NOT NULL COMMENT '快照：受理时用例版本',
  `case_count` INT UNSIGNED NOT NULL COMMENT '快照：受理时用例数量',
  `judge_time_ms` INT UNSIGNED NULL DEFAULT NULL COMMENT '最大单用例耗时',
  `judge_memory_kb` INT UNSIGNED NULL DEFAULT NULL COMMENT '峰值内存',
  `error_message` VARCHAR(512) NULL DEFAULT NULL COMMENT '错误摘要，截断',
  `detail_json` MEDIUMTEXT NULL COMMENT '逐用例摘要，最多 50 条',
  `idempotency_key` VARCHAR(64) NOT NULL COMMENT '与 user_id 联合唯一',
  `judge_started_at` DATETIME(3) NULL DEFAULT NULL COMMENT '开始判题',
  `judge_finished_at` DATETIME(3) NULL DEFAULT NULL COMMENT '判题结束',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '受理时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_submit_public` (`public_id`),
  UNIQUE KEY `uk_submit_idem` (`user_id`, `idempotency_key`),
  KEY `idx_submit_user_time` (`user_id`, `created_at`),
  KEY `idx_submit_problem_status` (`problem_id`, `status`),
  KEY `idx_submit_status_time` (`status`, `created_at`),
  KEY `idx_submit_user_problem_status` (`user_id`, `problem_id`, `status`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_0900_ai_ci
  COMMENT = '提交记录（热表）';

-- 4.4.7 提交归档表：字段与主表逐列一致；public_id 唯一，幂等键只建普通索引
CREATE TABLE IF NOT EXISTS `submit_record_archive` (
  `id` BIGINT UNSIGNED NOT NULL COMMENT '主键，Snowflake，内部引用',
  `public_id` CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL COMMENT 'ULID，对外展示，唯一',
  `user_id` BIGINT UNSIGNED NOT NULL COMMENT '提交者',
  `problem_id` BIGINT UNSIGNED NOT NULL COMMENT '题目',
  `problem_title` VARCHAR(100) NOT NULL COMMENT '快照：受理时题目标题',
  `language` VARCHAR(16) NOT NULL COMMENT '白名单内',
  `code` MEDIUMTEXT NOT NULL COMMENT '源代码，写入后只读',
  `code_length` INT UNSIGNED NOT NULL COMMENT '字符数',
  `status` TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 排队，1 判题中，2 通过，3 答案错误，4 超时，5 内存超限，6 运行时异常，7 编译错误',
  `time_limit_ms` INT UNSIGNED NOT NULL COMMENT '快照：受理时题目时限',
  `memory_limit_mb` INT UNSIGNED NOT NULL COMMENT '快照：受理时内存限制',
  `case_version` INT UNSIGNED NOT NULL COMMENT '快照：受理时用例版本',
  `case_count` INT UNSIGNED NOT NULL COMMENT '快照：受理时用例数量',
  `judge_time_ms` INT UNSIGNED NULL DEFAULT NULL COMMENT '最大单用例耗时',
  `judge_memory_kb` INT UNSIGNED NULL DEFAULT NULL COMMENT '峰值内存',
  `error_message` VARCHAR(512) NULL DEFAULT NULL COMMENT '错误摘要，截断',
  `detail_json` MEDIUMTEXT NULL COMMENT '逐用例摘要，最多 50 条',
  `idempotency_key` VARCHAR(64) NOT NULL COMMENT '归档表不建唯一索引，仅普通索引',
  `judge_started_at` DATETIME(3) NULL DEFAULT NULL COMMENT '开始判题',
  `judge_finished_at` DATETIME(3) NULL DEFAULT NULL COMMENT '判题结束',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '受理时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_arch_public` (`public_id`),
  KEY `idx_arch_idem` (`user_id`, `idempotency_key`),
  KEY `idx_arch_user_time` (`user_id`, `created_at`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_0900_ai_ci
  COMMENT = '提交记录（归档表）';

-- 4.4.8 收藏表
CREATE TABLE IF NOT EXISTS `problem_favorite` (
  `user_id` BIGINT UNSIGNED NOT NULL COMMENT '用户编号',
  `problem_id` BIGINT UNSIGNED NOT NULL COMMENT '题目编号',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '收藏时间',
  PRIMARY KEY (`user_id`, `problem_id`),
  KEY `idx_fav_problem` (`problem_id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_0900_ai_ci
  COMMENT = '题目收藏';

USE `oj_judge`;

-- 4.4.5 用例表：只有评测用例，没有 type、没有样例行
CREATE TABLE IF NOT EXISTS `test_case` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `problem_id` BIGINT UNSIGNED NOT NULL COMMENT '所属题目',
  `case_version` INT UNSIGNED NOT NULL COMMENT '所属评测集版本',
  `case_no` INT UNSIGNED NOT NULL COMMENT '序号，同版本内唯一',
  `input_data` MEDIUMTEXT NOT NULL COMMENT '输入',
  `output_data` MEDIUMTEXT NOT NULL COMMENT '期望输出',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_case` (`problem_id`, `case_version`, `case_no`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_0900_ai_ci
  COMMENT = '评测用例（仅引擎可读正文）';
