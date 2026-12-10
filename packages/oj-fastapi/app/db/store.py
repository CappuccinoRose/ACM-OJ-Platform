"""SQL 语义逐条对齐 packages/oj-go/internal/repository。"""

from __future__ import annotations

from datetime import datetime
from typing import Any

from sqlalchemy import bindparam, text
from sqlalchemy.engine import Engine
from sqlalchemy.exc import IntegrityError

from app import constants
from app.envelope import from_db, to_db


class NotFound(Exception):
    """记录不存在。"""


class Duplicate(Exception):
    """唯一键冲突。"""


class Stale(Exception):
    """乐观锁版本冲突。"""


USER_COLUMNS = (
    "id, username, password_hash, role, status, token_version, "
    "submit_count, solved_count, last_login_at, created_at, updated_at"
)

PROBLEM_COLUMNS = (
    "p.id, p.title, p.difficulty, p.description, p.input_desc, p.output_desc, "
    "p.sample_input, p.sample_output, p.hint, p.time_limit_ms, p.memory_limit_mb, "
    "p.case_version, p.case_count, p.case_bytes, p.case_updated_at, p.status, "
    "p.version, p.submit_count, p.accepted_count, p.is_deleted, p.created_by, "
    "p.created_at, p.updated_at"
)

SUBMISSION_DETAIL_COLUMNS = (
    "id, public_id, user_id, problem_id, problem_title, language, code, code_length, "
    "status, time_limit_ms, memory_limit_mb, case_version, case_count, "
    "judge_time_ms, judge_memory_kb, error_message, detail_json, idempotency_key, "
    "judge_started_at, judge_finished_at, created_at"
)

SUBMISSION_SUMMARY_COLUMNS = (
    "id, public_id, user_id, problem_id, problem_title, language, "
    "status, judge_time_ms, judge_memory_kb, created_at"
)


def _is_duplicate(exc: IntegrityError) -> bool:
    args = getattr(exc.orig, "args", ())
    return bool(args) and args[0] == 1062


def _user(row: Any) -> dict[str, Any]:
    data = dict(row)
    data["last_login_at"] = from_db(data.get("last_login_at"))
    data["created_at"] = from_db(data.get("created_at"))
    data["updated_at"] = from_db(data.get("updated_at"))
    return data


def _tag(row: Any) -> dict[str, Any]:
    return {"id": row["id"], "name": row["name"], "created_at": from_db(row["created_at"])}


def _problem(row: Any) -> dict[str, Any]:
    data = dict(row)
    data["case_updated_at"] = from_db(data.get("case_updated_at"))
    data["created_at"] = from_db(data.get("created_at"))
    data["updated_at"] = from_db(data.get("updated_at"))
    data["is_deleted"] = bool(data.get("is_deleted"))
    data["favorited"] = bool(data.get("favorited", 0))
    data["tags"] = []
    return data


def _submission(row: Any) -> dict[str, Any]:
    data = dict(row)
    for key in ("judge_started_at", "judge_finished_at", "created_at"):
        if key in data:
            data[key] = from_db(data.get(key))
    return data


class Store:
    """数据访问入口；事务与查询集中在 repository 语义的同一层。"""

    def __init__(self, engine: Engine) -> None:
        self.engine = engine

    # ------------------------------------------------------------ 用户

    def create_user(self, username: str, password_hash: str) -> int:
        try:
            with self.engine.begin() as conn:
                result = conn.execute(
                    text(
                        "INSERT INTO `user` (username, password_hash, role, status, token_version) "
                        "VALUES (:username, :password_hash, 0, 1, 1)"
                    ),
                    {"username": username, "password_hash": password_hash},
                )
                return int(result.lastrowid or 0)
        except IntegrityError as exc:
            if _is_duplicate(exc):
                raise Duplicate() from exc
            raise

    def get_user_by_username(self, username: str) -> dict[str, Any]:
        with self.engine.connect() as conn:
            row = conn.execute(
                text(
                    "SELECT " + USER_COLUMNS + " FROM `user` WHERE username = :username LIMIT 1"
                ),
                {"username": username},
            ).mappings().first()
        if row is None:
            raise NotFound()
        return _user(row)

    def get_user_by_id(self, user_id: int) -> dict[str, Any]:
        with self.engine.connect() as conn:
            row = conn.execute(
                text("SELECT " + USER_COLUMNS + " FROM `user` WHERE id = :id LIMIT 1"),
                {"id": user_id},
            ).mappings().first()
        if row is None:
            raise NotFound()
        return _user(row)

    def touch_login(self, user_id: int) -> None:
        with self.engine.begin() as conn:
            conn.execute(
                text("UPDATE `user` SET last_login_at = CURRENT_TIMESTAMP(3) WHERE id = :id"),
                {"id": user_id},
            )

    def change_password(self, user_id: int, password_hash: str) -> None:
        with self.engine.begin() as conn:
            result = conn.execute(
                text(
                    "UPDATE `user` SET password_hash = :hash, token_version = token_version + 1 "
                    "WHERE id = :id"
                ),
                {"hash": password_hash, "id": user_id},
            )
            if result.rowcount == 0:
                raise NotFound()

    def update_user_status(self, user_id: int, status: int) -> None:
        with self.engine.begin() as conn:
            result = conn.execute(
                text(
                    "UPDATE `user` SET status = :status, token_version = token_version + 1 "
                    "WHERE id = :id"
                ),
                {"status": status, "id": user_id},
            )
            if result.rowcount == 0:
                raise NotFound()

    def list_users(
        self, keyword: str, status: int | None, role: int | None, page: int, page_size: int
    ) -> tuple[list[dict[str, Any]], int]:
        conditions = ["1 = 1"]
        params: dict[str, Any] = {}
        if keyword != "":
            conditions.append("username LIKE :keyword")
            params["keyword"] = "%" + keyword + "%"
        if status is not None:
            conditions.append("status = :status")
            params["status"] = status
        if role is not None:
            conditions.append("role = :role")
            params["role"] = role
        where = " AND ".join(conditions)

        with self.engine.connect() as conn:
            total = int(
                conn.execute(text("SELECT COUNT(*) FROM `user` WHERE " + where), params).scalar()
                or 0
            )
            rows = conn.execute(
                text(
                    "SELECT "
                    + USER_COLUMNS
                    + " FROM `user` WHERE "
                    + where
                    + " ORDER BY id DESC LIMIT :limit OFFSET :offset"
                ),
                {**params, "limit": page_size, "offset": (page - 1) * page_size},
            ).mappings().all()
        return [_user(row) for row in rows], total

    # ------------------------------------------------------------ 标签

    def list_tags(self) -> list[dict[str, Any]]:
        with self.engine.connect() as conn:
            rows = conn.execute(
                text("SELECT id, name, created_at FROM tag ORDER BY name ASC")
            ).mappings().all()
        return [_tag(row) for row in rows]

    def create_tag(self, name: str) -> int:
        try:
            with self.engine.begin() as conn:
                result = conn.execute(
                    text("INSERT INTO tag (name) VALUES (:name)"), {"name": name}
                )
                return int(result.lastrowid or 0)
        except IntegrityError as exc:
            if _is_duplicate(exc):
                raise Duplicate() from exc
            raise

    def get_tag(self, tag_id: int) -> dict[str, Any]:
        with self.engine.connect() as conn:
            row = conn.execute(
                text("SELECT id, name, created_at FROM tag WHERE id = :id"), {"id": tag_id}
            ).mappings().first()
        if row is None:
            raise NotFound()
        return _tag(row)

    def rename_tag(self, tag_id: int, name: str) -> None:
        try:
            with self.engine.begin() as conn:
                result = conn.execute(
                    text("UPDATE tag SET name = :name WHERE id = :id"),
                    {"name": name, "id": tag_id},
                )
                if result.rowcount == 0:
                    raise NotFound()
        except IntegrityError as exc:
            if _is_duplicate(exc):
                raise Duplicate() from exc
            raise

    def delete_tag(self, tag_id: int) -> None:
        with self.engine.begin() as conn:
            conn.execute(
                text("DELETE FROM problem_tag WHERE tag_id = :id"), {"id": tag_id}
            )
            result = conn.execute(text("DELETE FROM tag WHERE id = :id"), {"id": tag_id})
            if result.rowcount == 0:
                raise NotFound()

    # ------------------------------------------------------------ 收藏

    def add_favorite(self, user_id: int, problem_id: int) -> None:
        with self.engine.begin() as conn:
            conn.execute(
                text(
                    "INSERT IGNORE INTO problem_favorite (user_id, problem_id) "
                    "VALUES (:user_id, :problem_id)"
                ),
                {"user_id": user_id, "problem_id": problem_id},
            )

    def remove_favorite(self, user_id: int, problem_id: int) -> None:
        with self.engine.begin() as conn:
            conn.execute(
                text(
                    "DELETE FROM problem_favorite "
                    "WHERE user_id = :user_id AND problem_id = :problem_id"
                ),
                {"user_id": user_id, "problem_id": problem_id},
            )

    def list_favorites(
        self, user_id: int, page: int, page_size: int
    ) -> tuple[list[dict[str, Any]], int]:
        with self.engine.connect() as conn:
            total = int(
                conn.execute(
                    text(
                        "SELECT COUNT(*) FROM problem_favorite f JOIN problem p ON p.id = f.problem_id "
                        "WHERE f.user_id = :user_id AND p.is_deleted = 0 AND p.status = 1"
                    ),
                    {"user_id": user_id},
                ).scalar()
                or 0
            )
            rows = conn.execute(
                text(
                    "SELECT "
                    + PROBLEM_COLUMNS
                    + ", 1 AS favorited FROM problem_favorite f JOIN problem p ON p.id = f.problem_id "
                    "WHERE f.user_id = :user_id AND p.is_deleted = 0 AND p.status = 1 "
                    "ORDER BY f.created_at DESC, p.id DESC LIMIT :limit OFFSET :offset"
                ),
                {
                    "user_id": user_id,
                    "limit": page_size,
                    "offset": (page - 1) * page_size,
                },
            ).mappings().all()
            problems = [_problem(row) for row in rows]
            self._attach_tags(conn, problems)
        return problems, total

    # ------------------------------------------------------------ 题目

    def get_problem(self, problem_id: int) -> dict[str, Any]:
        with self.engine.connect() as conn:
            row = conn.execute(
                text(
                    "SELECT "
                    + PROBLEM_COLUMNS
                    + " FROM problem p WHERE p.id = :id AND p.is_deleted = 0"
                ),
                {"id": problem_id},
            ).mappings().first()
        if row is None:
            raise NotFound()
        return _problem(row)

    def get_problem_with_favorite(self, problem_id: int, user_id: int) -> dict[str, Any]:
        with self.engine.connect() as conn:
            row = conn.execute(
                text(
                    "SELECT "
                    + PROBLEM_COLUMNS
                    + ", EXISTS(SELECT 1 FROM problem_favorite f WHERE f.problem_id = p.id "
                    "AND f.user_id = :user_id) AS favorited FROM problem p "
                    "WHERE p.id = :id AND p.is_deleted = 0"
                ),
                {"id": problem_id, "user_id": user_id},
            ).mappings().first()
        if row is None:
            raise NotFound()
        return _problem(row)

    def list_problems(
        self,
        keyword: str,
        difficulty: int | None,
        tag_id: int | None,
        status: int | None,
        page: int,
        page_size: int,
        user_id: int,
        admin: bool,
    ) -> tuple[list[dict[str, Any]], int]:
        conditions = ["p.is_deleted = 0"]
        params: dict[str, Any] = {}
        if keyword != "":
            conditions.append("p.title LIKE :keyword")
            params["keyword"] = "%" + keyword + "%"
        if difficulty is not None:
            conditions.append("p.difficulty = :difficulty")
            params["difficulty"] = difficulty
        if tag_id is not None:
            conditions.append(
                "EXISTS(SELECT 1 FROM problem_tag pt WHERE pt.problem_id = p.id AND pt.tag_id = :tag_id)"
            )
            params["tag_id"] = tag_id
        if admin and status is not None:
            conditions.append("p.status = :status")
            params["status"] = status
        elif not admin:
            conditions.append("p.status = 1")
        where = " AND ".join(conditions)

        with self.engine.connect() as conn:
            total = int(
                conn.execute(
                    text("SELECT COUNT(*) FROM problem p WHERE " + where), params
                ).scalar()
                or 0
            )
            query_params: dict[str, Any] = dict(params)
            if user_id > 0:
                favorited_expr = (
                    "EXISTS(SELECT 1 FROM problem_favorite f WHERE f.problem_id = p.id "
                    "AND f.user_id = :fav_user_id)"
                )
                query_params["fav_user_id"] = user_id
            else:
                favorited_expr = "0"
            rows = conn.execute(
                text(
                    "SELECT "
                    + PROBLEM_COLUMNS
                    + ", "
                    + favorited_expr
                    + " AS favorited FROM problem p WHERE "
                    + where
                    + " ORDER BY p.updated_at DESC, p.id DESC LIMIT :limit OFFSET :offset"
                ),
                {**query_params, "limit": page_size, "offset": (page - 1) * page_size},
            ).mappings().all()
            problems = [_problem(row) for row in rows]
            self._attach_tags(conn, problems)
        return problems, total

    def _attach_tags(self, conn: Any, problems: list[dict[str, Any]]) -> None:
        if not problems:
            return
        ids = [problem["id"] for problem in problems]
        index = {problem_id: position for position, problem_id in enumerate(ids)}
        rows = conn.execute(
            text(
                "SELECT pt.problem_id, t.id, t.name, t.created_at "
                "FROM problem_tag pt JOIN tag t ON t.id = pt.tag_id "
                "WHERE pt.problem_id IN :ids ORDER BY t.name ASC"
            ).bindparams(bindparam("ids", expanding=True)),
            {"ids": ids},
        ).mappings().all()
        for row in rows:
            position = index.get(row["problem_id"])
            if position is not None:
                problems[position]["tags"].append(_tag(row))

    def load_problem_tags(self, problem_id: int) -> list[dict[str, Any]]:
        with self.engine.connect() as conn:
            rows = conn.execute(
                text(
                    "SELECT t.id, t.name, t.created_at FROM problem_tag pt "
                    "JOIN tag t ON t.id = pt.tag_id WHERE pt.problem_id = :id ORDER BY t.name ASC"
                ),
                {"id": problem_id},
            ).mappings().all()
        return [_tag(row) for row in rows]

    def create_problem(self, problem: dict[str, Any], created_by: int) -> int:
        with self.engine.begin() as conn:
            result = conn.execute(
                text(
                    "INSERT INTO problem (title, difficulty, description, input_desc, output_desc, "
                    "sample_input, sample_output, hint, time_limit_ms, memory_limit_mb, "
                    "status, version, created_by) "
                    "VALUES (:title, :difficulty, :description, :input_desc, :output_desc, "
                    ":sample_input, :sample_output, :hint, :time_limit_ms, :memory_limit_mb, "
                    "0, 1, :created_by)"
                ),
                {
                    "title": problem["title"],
                    "difficulty": problem["difficulty"],
                    "description": problem["description"],
                    "input_desc": problem["input_desc"],
                    "output_desc": problem["output_desc"],
                    "sample_input": problem["sample_input"],
                    "sample_output": problem["sample_output"],
                    "hint": problem["hint"],
                    "time_limit_ms": problem["time_limit_ms"],
                    "memory_limit_mb": problem["memory_limit_mb"],
                    "created_by": created_by,
                },
            )
            return int(result.lastrowid or 0)

    def update_problem(self, problem: dict[str, Any]) -> None:
        with self.engine.begin() as conn:
            result = conn.execute(
                text(
                    "UPDATE problem SET title = :title, difficulty = :difficulty, "
                    "description = :description, input_desc = :input_desc, output_desc = :output_desc, "
                    "sample_input = :sample_input, sample_output = :sample_output, hint = :hint, "
                    "time_limit_ms = :time_limit_ms, memory_limit_mb = :memory_limit_mb, "
                    "version = version + 1 WHERE id = :id AND version = :version AND is_deleted = 0"
                ),
                {
                    "title": problem["title"],
                    "difficulty": problem["difficulty"],
                    "description": problem["description"],
                    "input_desc": problem["input_desc"],
                    "output_desc": problem["output_desc"],
                    "sample_input": problem["sample_input"],
                    "sample_output": problem["sample_output"],
                    "hint": problem["hint"],
                    "time_limit_ms": problem["time_limit_ms"],
                    "memory_limit_mb": problem["memory_limit_mb"],
                    "id": problem["id"],
                    "version": problem["version"],
                },
            )
            if result.rowcount == 0:
                raise Stale()

    def set_problem_status(self, problem_id: int, status: int) -> None:
        with self.engine.begin() as conn:
            result = conn.execute(
                text(
                    "UPDATE problem SET status = :status, version = version + 1 "
                    "WHERE id = :id AND is_deleted = 0"
                ),
                {"status": status, "id": problem_id},
            )
            if result.rowcount == 0:
                raise NotFound()

    def soft_delete_problem(self, problem_id: int) -> None:
        with self.engine.begin() as conn:
            result = conn.execute(
                text(
                    "UPDATE problem SET is_deleted = 1, version = version + 1 "
                    "WHERE id = :id AND is_deleted = 0"
                ),
                {"id": problem_id},
            )
            if result.rowcount == 0:
                raise NotFound()

    # ------------------------------------------------------------ 用例

    def replace_test_cases(
        self, problem_id: int, cases: list[dict[str, Any]], total_bytes: int, updated_at: datetime
    ) -> dict[str, Any]:
        with self.engine.begin() as conn:
            row = conn.execute(
                text(
                    "SELECT case_version FROM problem WHERE id = :id AND is_deleted = 0 FOR UPDATE"
                ),
                {"id": problem_id},
            ).first()
            if row is None:
                raise NotFound()
            new_version = int(row[0]) + 1
            statement = text(
                "INSERT INTO oj_judge.test_case "
                "(problem_id, case_version, case_no, input_data, output_data) "
                "VALUES (:problem_id, :case_version, :case_no, :input_data, :output_data)"
            )
            for item in cases:
                conn.execute(
                    statement,
                    {
                        "problem_id": problem_id,
                        "case_version": new_version,
                        "case_no": item["case_no"],
                        "input_data": item["input"],
                        "output_data": item["output"],
                    },
                )
            conn.execute(
                text(
                    "UPDATE problem SET case_version = :case_version, case_count = :case_count, "
                    "case_bytes = :case_bytes, case_updated_at = :case_updated_at WHERE id = :id"
                ),
                {
                    "case_version": new_version,
                    "case_count": len(cases),
                    "case_bytes": total_bytes,
                    "case_updated_at": updated_at,
                    "id": problem_id,
                },
            )
        return {
            "case_version": new_version,
            "case_count": len(cases),
            "case_bytes": total_bytes,
            "case_updated_at": from_db(updated_at),
        }

    # ------------------------------------------------------------ 提交

    def create_submission(self, submission: dict[str, Any]) -> None:
        try:
            with self.engine.begin() as conn:
                conn.execute(
                    text(
                        "INSERT INTO submit_record (id, public_id, user_id, problem_id, problem_title, "
                        "language, code, code_length, status, time_limit_ms, memory_limit_mb, "
                        "case_version, case_count, idempotency_key, created_at) "
                        "VALUES (:id, :public_id, :user_id, :problem_id, :problem_title, :language, "
                        ":code, :code_length, 0, :time_limit_ms, :memory_limit_mb, :case_version, "
                        ":case_count, :idempotency_key, :created_at)"
                    ),
                    submission,
                )
        except IntegrityError as exc:
            if _is_duplicate(exc):
                raise Duplicate() from exc
            raise

    def find_by_idempotency_key(self, key: str) -> dict[str, Any]:
        with self.engine.connect() as conn:
            row = conn.execute(
                text(
                    "SELECT "
                    + SUBMISSION_DETAIL_COLUMNS
                    + " FROM submit_record WHERE idempotency_key = :key "
                    "ORDER BY created_at DESC, id DESC LIMIT 1"
                ),
                {"key": key},
            ).mappings().first()
            if row is not None:
                return _submission(row)
            row = conn.execute(
                text(
                    "SELECT "
                    + SUBMISSION_DETAIL_COLUMNS
                    + " FROM submit_record_archive WHERE idempotency_key = :key "
                    "ORDER BY created_at DESC, id DESC LIMIT 1"
                ),
                {"key": key},
            ).mappings().first()
        if row is None:
            raise NotFound()
        return _submission(row)

    def get_submission_by_public_id(self, public_id: str) -> dict[str, Any]:
        with self.engine.connect() as conn:
            for table in ("submit_record", "submit_record_archive"):
                row = conn.execute(
                    text(
                        "SELECT "
                        + SUBMISSION_DETAIL_COLUMNS
                        + " FROM "
                        + table
                        + " WHERE public_id = :public_id LIMIT 1"
                    ),
                    {"public_id": public_id},
                ).mappings().first()
                if row is not None:
                    return _submission(row)
        raise NotFound()

    def owns_submission(self, user_id: int, public_id: str) -> bool:
        with self.engine.connect() as conn:
            for table in ("submit_record", "submit_record_archive"):
                count = (
                    conn.execute(
                        text(
                            "SELECT COUNT(*) FROM "
                            + table
                            + " WHERE public_id = :public_id AND user_id = :user_id"
                        ),
                        {"public_id": public_id, "user_id": user_id},
                    ).scalar()
                    or 0
                )
                if int(count) > 0:
                    return True
        return False

    def list_submissions(
        self, filters: dict[str, Any], page_size: int
    ) -> tuple[list[dict[str, Any]], tuple[datetime, int] | None]:
        limit = page_size + 1
        items = self._query_submissions("submit_record", filters, limit)
        if len(items) >= limit:
            return items[:page_size], _cursor_of(items[page_size - 1])

        archive_filters = dict(filters)
        if items:
            archive_filters["cursor"] = _cursor_of(items[-1])
        remaining = limit - len(items)
        items.extend(self._query_submissions("submit_record_archive", archive_filters, remaining))
        if len(items) >= limit:
            return items[:page_size], _cursor_of(items[page_size - 1])
        return items, None

    def _query_submissions(
        self, table: str, filters: dict[str, Any], limit: int
    ) -> list[dict[str, Any]]:
        conditions = ["1 = 1"]
        params: dict[str, Any] = {}
        if filters.get("user_id") is not None:
            conditions.append("user_id = :user_id")
            params["user_id"] = filters["user_id"]
        if filters.get("problem_id") is not None:
            conditions.append("problem_id = :problem_id")
            params["problem_id"] = filters["problem_id"]
        if filters.get("status") is not None:
            conditions.append("status = :status")
            params["status"] = filters["status"]
        if filters.get("language"):
            conditions.append("language = :language")
            params["language"] = filters["language"]
        if filters.get("from_time") is not None:
            conditions.append("created_at >= :from_time")
            params["from_time"] = filters["from_time"]
        if filters.get("to_time") is not None:
            conditions.append("created_at <= :to_time")
            params["to_time"] = filters["to_time"]
        cursor = filters.get("cursor")
        if cursor is not None:
            conditions.append("(created_at < :cursor_time OR (created_at = :cursor_time AND id < :cursor_id))")
            params["cursor_time"] = cursor[0]
            params["cursor_id"] = cursor[1]
        query = (
            "SELECT "
            + SUBMISSION_SUMMARY_COLUMNS
            + " FROM "
            + table
            + " WHERE "
            + " AND ".join(conditions)
            + " ORDER BY created_at DESC, id DESC LIMIT :limit"
        )
        with self.engine.connect() as conn:
            rows = conn.execute(
                text(query), {**params, "limit": limit}
            ).mappings().all()
        return [_submission(row) for row in rows]

    def mark_judging(self, public_id: str, started_at: datetime) -> bool:
        with self.engine.begin() as conn:
            result = conn.execute(
                text(
                    "UPDATE submit_record SET status = 1, "
                    "judge_started_at = COALESCE(judge_started_at, :started_at) "
                    "WHERE public_id = :public_id AND status = 0"
                ),
                {"started_at": started_at, "public_id": public_id},
            )
            return result.rowcount > 0

    def apply_result(
        self,
        public_id: str,
        status: int,
        judge_time_ms: int,
        judge_memory_kb: int,
        error_message: str | None,
        detail_json: str | None,
        finished_at: datetime,
    ) -> bool:
        applied = False
        with self.engine.begin() as conn:
            row = conn.execute(
                text(
                    "SELECT id, user_id, problem_id, status FROM submit_record "
                    "WHERE public_id = :public_id FOR UPDATE"
                ),
                {"public_id": public_id},
            ).first()
            if row is None:
                return False
            internal_id, user_id, problem_id, current = (
                int(row[0]),
                int(row[1]),
                int(row[2]),
                int(row[3]),
            )
            if current >= constants.STATUS_ACCEPTED:
                return False

            prior_accepted = 0
            if status == constants.STATUS_ACCEPTED:
                prior_accepted = int(
                    conn.execute(
                        text(
                            "SELECT "
                            "(SELECT COUNT(*) FROM submit_record WHERE user_id = :user_id "
                            "AND problem_id = :problem_id AND status = 2 AND id <> :id) "
                            "+ (SELECT COUNT(*) FROM submit_record_archive WHERE user_id = :user_id "
                            "AND problem_id = :problem_id AND status = 2)"
                        ),
                        {
                            "user_id": user_id,
                            "problem_id": problem_id,
                            "id": internal_id,
                        },
                    ).scalar()
                    or 0
                )

            result = conn.execute(
                text(
                    "UPDATE submit_record SET status = :status, judge_time_ms = :judge_time_ms, "
                    "judge_memory_kb = :judge_memory_kb, error_message = :error_message, "
                    "detail_json = :detail_json, "
                    "judge_started_at = COALESCE(judge_started_at, :finished_at), "
                    "judge_finished_at = :finished_at WHERE id = :id AND status IN (0, 1)"
                ),
                {
                    "status": status,
                    "judge_time_ms": judge_time_ms,
                    "judge_memory_kb": judge_memory_kb,
                    "error_message": error_message,
                    "detail_json": detail_json,
                    "finished_at": finished_at,
                    "id": internal_id,
                },
            )
            if result.rowcount == 0:
                return False
            applied = True

            solved_increment = (
                1 if status == constants.STATUS_ACCEPTED and prior_accepted == 0 else 0
            )
            conn.execute(
                text(
                    "UPDATE `user` SET submit_count = submit_count + 1, "
                    "solved_count = solved_count + :solved WHERE id = :id"
                ),
                {"solved": solved_increment, "id": user_id},
            )
            accepted_increment = 1 if status == constants.STATUS_ACCEPTED else 0
            conn.execute(
                text(
                    "UPDATE problem SET submit_count = submit_count + 1, "
                    "accepted_count = accepted_count + :accepted WHERE id = :id"
                ),
                {"accepted": accepted_increment, "id": problem_id},
            )
        return applied

    def list_judging_ids(self) -> list[int]:
        with self.engine.connect() as conn:
            rows = conn.execute(
                text("SELECT id FROM submit_record WHERE status = 1")
            ).all()
        return [int(row[0]) for row in rows]

    # ------------------------------------------------------------ 统计

    def overview(self) -> dict[str, int]:
        with self.engine.connect() as conn:
            user_count = int(conn.execute(text("SELECT COUNT(*) FROM `user`")).scalar() or 0)
            problem_count = int(
                conn.execute(
                    text("SELECT COUNT(*) FROM problem WHERE is_deleted = 0 AND status = 1")
                ).scalar()
                or 0
            )
            submission_count = int(
                conn.execute(text("SELECT COUNT(*) FROM submit_record")).scalar() or 0
            ) + int(
                conn.execute(text("SELECT COUNT(*) FROM submit_record_archive")).scalar() or 0
            )
            accepted_count = int(
                conn.execute(text("SELECT COUNT(*) FROM submit_record WHERE status = 2")).scalar()
                or 0
            ) + int(
                conn.execute(
                    text("SELECT COUNT(*) FROM submit_record_archive WHERE status = 2")
                ).scalar()
                or 0
            )
            rows = conn.execute(
                text(
                    "SELECT difficulty, COUNT(*) FROM problem "
                    "WHERE is_deleted = 0 AND status = 1 GROUP BY difficulty"
                )
            ).all()
        distribution = {1: 0, 2: 0, 3: 0}
        for difficulty, count in rows:
            if int(difficulty) in distribution:
                distribution[int(difficulty)] = int(count)
        return {
            "user_count": user_count,
            "problem_count": problem_count,
            "submission_count": submission_count,
            "accepted_submission_count": accepted_count,
            "easy_count": distribution[1],
            "medium_count": distribution[2],
            "hard_count": distribution[3],
        }


def _cursor_of(submission: dict[str, Any]) -> tuple[datetime, int] | None:
    if submission["id"] == 0:
        return None
    return (to_db(submission["created_at"]), int(submission["id"]))
