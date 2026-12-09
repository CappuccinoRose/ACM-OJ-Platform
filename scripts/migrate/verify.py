#!/usr/bin/env python3
"""迁移结果与授权不对称性校验（CI / 本地均可用）。

验证内容：
1. `oj` 与 `oj_judge` 正好 8 张业务表；
2. `oj_judge.test_case_meta` 视图存在；
3. oj_app 可向 test_case INSERT、可 DELETE，但 SELECT / UPDATE 被拒绝；
4. oj_app 可读元信息视图，读不到正文；
5. oj_engine_ro 可读 test_case，但无业务库权限。

环境变量：
    MIGRATE_DB_HOST / MIGRATE_DB_PORT / MIGRATE_DB_USER / MIGRATE_DB_PASSWORD
    OJ_APP_DB_PASSWORD / OJ_ENGINE_DB_PASSWORD
"""

from __future__ import annotations

import os
import sys
from typing import Iterable

try:
    import pymysql
except ImportError:  # pragma: no cover
    print("缺少依赖 PyMySQL，请先执行: python -m pip install -r scripts/migrate/requirements.txt", file=sys.stderr)
    sys.exit(2)

EXPECTED_TABLES = {
    ("oj", "user"),
    ("oj", "problem"),
    ("oj", "tag"),
    ("oj", "problem_tag"),
    ("oj", "submit_record"),
    ("oj", "submit_record_archive"),
    ("oj", "problem_favorite"),
    ("oj_judge", "test_case"),
}
DENIED = {1142, 1143}  # 1142 表级拒绝；1143 列级拒绝


class VerifyError(RuntimeError):
    pass


def env(name: str, default: str | None = None) -> str:
    value = os.environ.get(name, default)
    if value is None:
        raise VerifyError(f"缺少环境变量 {name}")
    return value


def connect(user: str, password: str, database: str | None = None) -> pymysql.connections.Connection:
    return pymysql.connect(
        host=env("MIGRATE_DB_HOST", "127.0.0.1"),
        port=int(env("MIGRATE_DB_PORT", "3306")),
        user=user,
        password=password,
        database=database,
        charset="utf8mb4",
        autocommit=True,
        connect_timeout=10,
    )


def query(conn: pymysql.connections.Connection, sql: str, params: Iterable[object] = ()) -> list[tuple]:
    with conn.cursor() as cursor:
        cursor.execute(sql, tuple(params))
        return list(cursor.fetchall())


def must_succeed(conn: pymysql.connections.Connection, sql: str, params: Iterable[object] = ()) -> list[tuple]:
    try:
        return query(conn, sql, params)
    except pymysql.MySQLError as exc:
        raise VerifyError(f"预期成功但失败: {sql} -> {exc}") from exc


def must_deny(conn: pymysql.connections.Connection, sql: str, params: Iterable[object] = ()) -> None:
    try:
        query(conn, sql, params)
    except pymysql.MySQLError as exc:
        if exc.args and exc.args[0] in DENIED:
            return
        raise VerifyError(f"预期权限拒绝但得到其他错误: {sql} -> {exc}") from exc
    raise VerifyError(f"预期权限拒绝但执行成功: {sql}")


def main() -> int:
    try:
        admin = connect(
            env("MIGRATE_DB_USER", "root"),
            env("MIGRATE_DB_PASSWORD", ""),
        )
        try:
            rows = query(
                admin,
                """
                SELECT table_schema, table_name
                FROM information_schema.tables
                WHERE table_schema IN ('oj', 'oj_judge') AND table_type = 'BASE TABLE'
                """,
            )
            actual = {
                (row[0], row[1])
                for row in rows
                if not (row[0] == "oj_judge" and row[1] == "schema_migration")
            }
            if actual != EXPECTED_TABLES:
                missing = EXPECTED_TABLES - actual
                extra = actual - EXPECTED_TABLES
                raise VerifyError(f"表集合不一致，缺少 {sorted(missing)}，多余 {sorted(extra)}")

            views = query(
                admin,
                """
                SELECT table_schema, table_name
                FROM information_schema.views
                WHERE table_schema = 'oj_judge' AND table_name = 'test_case_meta'
                """,
            )
            if not views:
                raise VerifyError("缺少视图 oj_judge.test_case_meta")
        finally:
            admin.close()

        app = connect("oj_app", env("OJ_APP_DB_PASSWORD"), "oj")
        try:
            must_succeed(
                app,
                """
                INSERT INTO oj_judge.test_case
                    (problem_id, case_version, case_no, input_data, output_data)
                VALUES (%s, %s, %s, %s, %s)
                """,
                (900001, 1, 1, "1 2", "3"),
            )
            must_deny(app, "SELECT input_data FROM oj_judge.test_case LIMIT 1")
            must_succeed(app, "SELECT problem_id, case_version FROM oj_judge.test_case LIMIT 1")
            must_deny(app, "UPDATE oj_judge.test_case SET input_data = 'x' WHERE problem_id = 900001")
            meta = must_succeed(app, "SELECT COUNT(*) FROM oj_judge.test_case_meta WHERE problem_id = 900001")
            if meta[0][0] != 1:
                raise VerifyError("oj_app 通过元信息视图未查到刚插入的用例元信息")
        finally:
            app.close()

        engine = connect("oj_engine_ro", env("OJ_ENGINE_DB_PASSWORD"), "oj_judge")
        try:
            rows = must_succeed(
                engine,
                "SELECT input_data FROM oj_judge.test_case WHERE problem_id = %s AND case_version = 1",
                (900001,),
            )
            if not rows or rows[0][0] != "1 2":
                raise VerifyError("oj_engine_ro 未能读取到用例正文")
            must_deny(engine, "SELECT COUNT(*) FROM oj.user")
        finally:
            engine.close()

        app = connect("oj_app", env("OJ_APP_DB_PASSWORD"), "oj")
        try:
            must_succeed(app, "DELETE FROM oj_judge.test_case WHERE problem_id = 900001")
        finally:
            app.close()

        print("迁移与授权校验通过：8 张表、元信息视图、用例正文非对称授权均符合设计。")
        return 0
    except (VerifyError, pymysql.MySQLError) as exc:
        print(f"校验失败：{exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
