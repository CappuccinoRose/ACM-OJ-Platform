#!/usr/bin/env python3
"""ACM-OJ 数据库迁移执行器（可重放）。

用法：
    python scripts/migrate/run.py                     # 应用未执行迁移
    python scripts/migrate/run.py --status            # 查看已应用版本
    python scripts/migrate/run.py --dry-run           # 只列出待应用文件
    python scripts/migrate/run.py --reapply           # 重新执行全部迁移（校验幂等）
    python scripts/migrate/run.py --apply-grants      # 迁移后渲染并执行账号授权

连接参数（环境变量）：
    MIGRATE_DB_HOST      默认 127.0.0.1
    MIGRATE_DB_PORT      默认 3306
    MIGRATE_DB_USER      默认 root
    MIGRATE_DB_PASSWORD  默认空

版本记录表固定在 `oj_judge.schema_migration`：业务账号对 oj_judge 只有 test_case 的
INSERT/DELETE 与视图 SELECT 权限，无法篡改迁移记录。
"""

from __future__ import annotations

import argparse
import hashlib
import os
import re
import sys
from pathlib import Path

try:
    import pymysql
    from pymysql.constants import CLIENT
except ImportError:  # pragma: no cover
    print("缺少依赖 PyMySQL，请先执行: python -m pip install -r scripts/migrate/requirements.txt", file=sys.stderr)
    sys.exit(2)

SCRIPT_DIR = Path(__file__).resolve().parent
DEFAULT_MIGRATIONS_DIR = SCRIPT_DIR / "migrations"
GRANTS_TEMPLATE = SCRIPT_DIR / "grants.sql.tpl"

TRACKING_SCHEMA = "oj_judge"
TRACKING_TABLE = "schema_migration"
PLACEHOLDER_PATTERN = re.compile(r"__OJ_[A-Z_]+__")


class MigrationError(RuntimeError):
    pass


def env(name: str, default: str | None = None) -> str:
    value = os.environ.get(name, default)
    if value is None:
        raise MigrationError(f"缺少环境变量 {name}")
    return value


def connect() -> pymysql.connections.Connection:
    try:
        return pymysql.connect(
            host=env("MIGRATE_DB_HOST", "127.0.0.1"),
            port=int(env("MIGRATE_DB_PORT", "3306")),
            user=env("MIGRATE_DB_USER", "root"),
            password=env("MIGRATE_DB_PASSWORD", ""),
            charset="utf8mb4",
            autocommit=True,
            connect_timeout=10,
            client_flag=CLIENT.MULTI_STATEMENTS,
        )
    except pymysql.MySQLError as exc:
        raise MigrationError(f"数据库连接失败: {exc}") from exc


def execute_script(conn: pymysql.connections.Connection, sql: str, source: str) -> None:
    try:
        with conn.cursor() as cursor:
            cursor.execute(sql)
            while cursor.nextset():
                pass
    except pymysql.MySQLError as exc:
        raise MigrationError(f"{source} 执行失败: {exc}") from exc


def ensure_database(conn: pymysql.connections.Connection, name: str) -> None:
    with conn.cursor() as cursor:
        cursor.execute("SHOW DATABASES LIKE %s", (name,))
        if cursor.fetchone() is not None:
            return
    execute_script(
        conn,
        f"CREATE DATABASE `{name}` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci",
        f"创建数据库 {name}",
    )


def ensure_tracking_table(conn: pymysql.connections.Connection) -> None:
    execute_script(
        conn,
        f"""
        CREATE TABLE IF NOT EXISTS `{TRACKING_SCHEMA}`.`{TRACKING_TABLE}` (
          `version` VARCHAR(64) NOT NULL COMMENT '迁移文件名（不含扩展名）',
          `checksum` CHAR(64) NOT NULL COMMENT '文件 SHA-256',
          `filename` VARCHAR(255) NOT NULL COMMENT '迁移文件名',
          `applied_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '应用时间',
          PRIMARY KEY (`version`)
        ) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci
          COMMENT = '迁移版本记录'
        """,
        "创建迁移记录表",
    )


def load_applied(conn: pymysql.connections.Connection) -> dict[str, tuple[str, str, str]]:
    with conn.cursor() as cursor:
        cursor.execute(
            f"SELECT version, checksum, filename, applied_at FROM `{TRACKING_SCHEMA}`.`{TRACKING_TABLE}`"
        )
        return {row[0]: (row[1], row[2], str(row[3])) for row in cursor.fetchall()}


def migration_files(directory: Path) -> list[Path]:
    if not directory.is_dir():
        raise MigrationError(f"迁移目录不存在: {directory}")
    files = sorted(path for path in directory.iterdir() if path.is_file() and path.suffix == ".sql")
    if not files:
        raise MigrationError(f"迁移目录中没有 .sql 文件: {directory}")
    return files


def file_checksum(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def print_status(applied: dict[str, tuple[str, str, str]], files: list[Path]) -> None:
    if not applied:
        print("尚未应用任何迁移。")
        return
    print(f"{'版本':<32} {'校验和':<12} {'应用时间':<24} 文件")
    for path in files:
        record = applied.get(path.stem)
        if record is None:
            print(f"{path.stem:<32} {'-':<12} {'-':<24} 待应用")
            continue
        checksum, filename, applied_at = record
        print(f"{path.stem:<32} {checksum[:12]:<12} {applied_at:<24} {filename}")
    extra = set(applied) - {path.stem for path in files}
    for version in sorted(extra):
        print(f"{version:<32} 记录存在但文件缺失")


def apply_migrations(
    conn: pymysql.connections.Connection,
    files: list[Path],
    applied: dict[str, tuple[str, str, str]],
    *,
    dry_run: bool,
    reapply: bool,
) -> None:
    pending: list[Path] = []
    for path in files:
        checksum = file_checksum(path)
        record = applied.get(path.stem)
        if record is not None:
            if record[0] != checksum:
                raise MigrationError(
                    f"已应用的迁移 {path.name} 校验和发生变化（记录 {record[0][:12]}，当前 {checksum[:12]}）。"
                    "禁止修改已发布迁移，请新增迁移文件。"
                )
            if not reapply:
                print(f"[skip] {path.name} 已应用")
                continue
            print(f"[reapply] {path.name}")
        else:
            print(f"[apply] {path.name}")
            pending.append(path)

        if dry_run:
            continue

        execute_script(conn, path.read_text(encoding="utf-8"), path.name)
        with conn.cursor() as cursor:
            cursor.execute(
                f"""
                INSERT INTO `{TRACKING_SCHEMA}`.`{TRACKING_TABLE}`
                    (`version`, `checksum`, `filename`, `applied_at`)
                VALUES (%s, %s, %s, CURRENT_TIMESTAMP(3))
                ON DUPLICATE KEY UPDATE
                    `checksum` = VALUES(`checksum`),
                    `filename` = VALUES(`filename`),
                    `applied_at` = VALUES(`applied_at`)
                """,
                (path.stem, checksum, path.name),
            )

    if dry_run:
        if pending:
            print(f"dry-run：待应用 {len(pending)} 个迁移。")
        else:
            print("dry-run：没有待应用迁移。")


def sql_escape(value: str) -> str:
    return value.replace("\\", "\\\\").replace("'", "''")


def apply_grants(conn: pymysql.connections.Connection) -> None:
    if not GRANTS_TEMPLATE.is_file():
        raise MigrationError(f"授权模板不存在: {GRANTS_TEMPLATE}")
    replacements = {
        "__OJ_APP_PASSWORD__": env("OJ_APP_DB_PASSWORD"),
        "__OJ_ENGINE_PASSWORD__": env("OJ_ENGINE_DB_PASSWORD"),
        "__OJ_MIGRATOR_PASSWORD__": env("OJ_MIGRATOR_DB_PASSWORD"),
    }
    sql = GRANTS_TEMPLATE.read_text(encoding="utf-8")
    for placeholder, value in replacements.items():
        sql = sql.replace(placeholder, sql_escape(value))

    leftover = PLACEHOLDER_PATTERN.findall(sql)
    if leftover:
        raise MigrationError(f"授权模板仍存在未替换占位符: {', '.join(sorted(set(leftover)))}")

    execute_script(conn, sql, "账号授权")
    print("[grants] oj_app / oj_engine_ro / oj_migrator 授权已应用")


def parse_args(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="ACM-OJ 可重放数据库迁移执行器")
    parser.add_argument("--dir", type=Path, default=DEFAULT_MIGRATIONS_DIR, help="迁移目录")
    parser.add_argument("--status", action="store_true", help="查看迁移状态")
    parser.add_argument("--dry-run", action="store_true", help="只列出待应用迁移")
    parser.add_argument("--reapply", action="store_true", help="重新执行全部迁移以校验幂等")
    parser.add_argument("--apply-grants", action="store_true", help="迁移后应用账号授权")
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv or sys.argv[1:])
    try:
        files = migration_files(args.dir)
        conn = connect()
        try:
            ensure_database(conn, "oj")
            ensure_database(conn, TRACKING_SCHEMA)
            ensure_tracking_table(conn)
            applied = load_applied(conn)

            if args.status:
                print_status(applied, files)
                return 0

            apply_migrations(conn, files, applied, dry_run=args.dry_run, reapply=args.reapply)
            if args.apply_grants and not args.dry_run:
                apply_grants(conn)
        finally:
            conn.close()
    except MigrationError as exc:
        print(f"迁移失败：{exc}", file=sys.stderr)
        return 1
    except pymysql.MySQLError as exc:  # pragma: no cover
        print(f"迁移失败（数据库错误）：{exc}", file=sys.stderr)
        return 1

    print("迁移完成。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
