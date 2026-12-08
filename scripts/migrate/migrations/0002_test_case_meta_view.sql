-- 0002_test_case_meta_view.sql
-- 只暴露用例元信息的视图：业务账号通过它盘点版本与清理判断，始终读不到正文。
-- 使用 SQL SECURITY DEFINER：视图创建者（迁移账号）具备基表 SELECT，业务账号只需视图 SELECT。

USE `oj_judge`;

CREATE OR REPLACE SQL SECURITY DEFINER VIEW `test_case_meta` AS
SELECT
  `problem_id` AS `problem_id`,
  `case_version` AS `case_version`,
  `case_no` AS `case_no`,
  OCTET_LENGTH(`input_data`) AS `input_bytes`,
  OCTET_LENGTH(`output_data`) AS `output_bytes`,
  `created_at` AS `created_at`
FROM `test_case`;
