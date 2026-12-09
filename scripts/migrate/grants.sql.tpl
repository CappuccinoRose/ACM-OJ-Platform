-- 账号与授权模板（由 scripts/migrate/run.py --apply-grants 渲染执行）
-- 占位符从环境变量注入，密码不写入仓库：
--   __OJ_APP_PASSWORD__       <- OJ_APP_DB_PASSWORD
--   __OJ_ENGINE_PASSWORD__    <- OJ_ENGINE_DB_PASSWORD
--   __OJ_MIGRATOR_PASSWORD__  <- OJ_MIGRATOR_DB_PASSWORD
-- 非对称授权是硬约束：业务账号读不到用例正文，引擎账号无业务库权限。

CREATE USER IF NOT EXISTS 'oj_app'@'%' IDENTIFIED BY '__OJ_APP_PASSWORD__';
ALTER USER 'oj_app'@'%' IDENTIFIED BY '__OJ_APP_PASSWORD__';
GRANT SELECT, INSERT, UPDATE, DELETE ON `oj`.* TO 'oj_app'@'%';
-- 列级 SELECT 仅用于按题目/版本清理，不包含 input_data/output_data；正文仍不可读。
GRANT SELECT (`problem_id`, `case_version`) ON `oj_judge`.`test_case` TO 'oj_app'@'%';
GRANT INSERT, DELETE ON `oj_judge`.`test_case` TO 'oj_app'@'%';
GRANT SELECT ON `oj_judge`.`test_case_meta` TO 'oj_app'@'%';

CREATE USER IF NOT EXISTS 'oj_engine_ro'@'%' IDENTIFIED BY '__OJ_ENGINE_PASSWORD__';
ALTER USER 'oj_engine_ro'@'%' IDENTIFIED BY '__OJ_ENGINE_PASSWORD__';
GRANT SELECT ON `oj_judge`.`test_case` TO 'oj_engine_ro'@'%';

CREATE USER IF NOT EXISTS 'oj_migrator'@'%' IDENTIFIED BY '__OJ_MIGRATOR_PASSWORD__';
ALTER USER 'oj_migrator'@'%' IDENTIFIED BY '__OJ_MIGRATOR_PASSWORD__';
GRANT ALL PRIVILEGES ON `oj`.* TO 'oj_migrator'@'%';
GRANT ALL PRIVILEGES ON `oj_judge`.* TO 'oj_migrator'@'%';
