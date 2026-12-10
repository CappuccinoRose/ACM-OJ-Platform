"""提交模块，行为对齐 packages/oj-go/internal/submission。"""

from __future__ import annotations

import base64
import binascii
import logging
from typing import Any

from app import constants, idgen
from app.auth import deps
from app.db.store import Duplicate, NotFound
from app.envelope import (
    ApiError,
    JsonBody,
    TIME_LOCATION,
    _offset,
    accepted,
    byte_length,
    format_time,
    from_db,
    invalid,
    now,
    ok,
    parse_int64_query,
    parse_time_query,
    rune_length,
    to_db,
)
from app.queue import publisher as publisher_module
from app.schemas import dto

log = logging.getLogger(__name__)

SUBMIT_FIELDS = ("problemId", "language", "code", "idempotencyKey")


def create(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_user(rt, request)
    payload = JsonBody.parse(body, SUBMIT_FIELDS)
    key = payload.get_str("idempotencyKey").strip()
    if key == "" or len(key) > 64:
        raise ApiError(constants.CODE_IDEMPOTENCY_MISSING)
    problem_id = payload.get_int("problemId")
    code = payload.get_str("code")
    language = payload.get_str("language")
    if problem_id < 1 or code == "":
        raise ApiError(constants.CODE_INVALID_PARAM)
    if len(code) > rt.config.code_max_bytes:
        raise ApiError(constants.CODE_CODE_TOO_LONG)
    if language not in constants.LANGUAGE_WHITELIST:
        raise ApiError(constants.CODE_UNSUPPORTED_LANG)

    # 幂等优先于限流：重试同一请求不因限流被拒，也不会产生第二条任务。
    try:
        existing = rt.store.find_by_idempotency_key(key)
    except NotFound:
        existing = None
    if existing is not None:
        return _replay(user["id"], existing)

    allowed, retry_after = rt.limiter.allow(user["id"])
    if not allowed:
        raise ApiError(constants.CODE_TOO_MANY_REQUESTS, {"retryAfterMs": retry_after})

    try:
        problem = rt.store.get_problem(problem_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    if problem["status"] != constants.PROBLEM_PUBLISHED:
        raise ApiError(constants.CODE_STATE_CONFLICT)

    internal_id = rt.snowflake.next_id()
    public_id = idgen.new_ulid()
    created_at = now()
    record = {
        "id": internal_id,
        "public_id": public_id,
        "user_id": user["id"],
        "problem_id": problem["id"],
        "problem_title": problem["title"],
        "language": language,
        "code": code,
        "code_length": rune_length(code),
        "time_limit_ms": problem["time_limit_ms"],
        "memory_limit_mb": problem["memory_limit_mb"],
        "case_version": problem["case_version"],
        "case_count": problem["case_count"],
        "idempotency_key": key,
        "created_at": to_db(created_at),
    }
    try:
        rt.store.create_submission(record)
    except Duplicate as exc:
        try:
            existing = rt.store.find_by_idempotency_key(key)
        except NotFound:
            raise ApiError(constants.CODE_INTERNAL) from exc
        return _replay(user["id"], existing)

    _publish_task(rt, record, request.state.trace_id)
    return accepted(dto.submission_accepted(public_id, constants.STATUS_PENDING, created_at))


def _replay(user_id: int, existing: dict[str, Any]) -> tuple[int, int, str, Any]:
    if existing["user_id"] != user_id:
        raise ApiError(constants.CODE_IDEM_OWNED_BY_OTHER)
    return accepted(
        dto.submission_accepted(
            existing["public_id"], existing["status"], existing["created_at"]
        )
    )


def _publish_task(rt: Any, record: dict[str, Any], trace_id: str) -> None:
    message = publisher_module.task_message(
        submission_id=record["id"],
        public_id=record["public_id"],
        problem_id=record["problem_id"],
        user_id=record["user_id"],
        owner=rt.config.owner,
        language=record["language"],
        code=record["code"],
        time_limit_ms=record["time_limit_ms"],
        memory_limit_mb=record["memory_limit_mb"],
        case_version=record["case_version"],
        case_count=record["case_count"],
        trace_id=trace_id,
        enqueued_at=format_time(now()),
    )
    try:
        rt.publisher.publish(message)
    except Exception as exc:
        # 投递失败不回滚受理记录，留给巡检补投；请求仍返回 202。
        log.warning(
            "publish judge task failed: public_id=%s err=%s", record["public_id"], exc
        )


def detail(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_user(rt, request)
    public_id = request.path_params.get("publicId") or ""
    try:
        submission = rt.store.get_submission_by_public_id(public_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    if submission["user_id"] != user["id"] and user["role"] != constants.ROLE_ADMIN:
        raise ApiError(constants.CODE_NOT_FOUND)
    if submission["user_id"] != user["id"]:
        log.info(
            "audit admin_submission_view actor=%s target_user=%s public_id=%s",
            user["id"],
            submission["user_id"],
            public_id,
        )
    return ok(dto.submission_detail(submission, rt.config.judge_detail_max))


def list_submissions(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    return _list(rt, request, admin_only=False)


def admin_list_submissions(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    return _list(rt, request, admin_only=True)


def _list(rt: Any, request: Any, admin_only: bool) -> tuple[int, int, str, Any]:
    if admin_only:
        user = deps.require_admin(rt, request)
    else:
        user = deps.require_user(rt, request)
    is_admin = user["role"] == constants.ROLE_ADMIN
    page_size = _parse_page_size(request.query_params.get("pageSize"), rt.config)
    filters: dict[str, Any] = {}

    if is_admin:
        user_id = parse_int64_query(request.query_params.get("userId"))
        filters["user_id"] = user_id
    else:
        filters["user_id"] = user["id"]

    filters["problem_id"] = parse_int64_query(request.query_params.get("problemId"))

    status: int | None = None
    raw_status = request.query_params.get("status")
    if raw_status:
        value = constants.SUBMISSION_STATUS_DB.get(raw_status)
        if value is None:
            raise ApiError(constants.CODE_INVALID_PARAM)
        status = value
    filters["status"] = status

    language = request.query_params.get("language") or ""
    if language:
        if language not in constants.LANGUAGE_WHITELIST:
            raise ApiError(constants.CODE_INVALID_PARAM)
        filters["language"] = language

    from_time = parse_time_query(request.query_params.get("from"))
    to_time = parse_time_query(request.query_params.get("to"))
    filters["from_time"] = to_db(from_time) if from_time else None
    filters["to_time"] = to_db(to_time) if to_time else None

    raw_cursor = request.query_params.get("cursor") or ""
    if raw_cursor:
        filters["cursor"] = _decode_cursor(raw_cursor)

    items, next_cursor = rt.store.list_submissions(filters, page_size)
    data = {
        "items": [dto.submission_summary(item) for item in items],
        "nextCursor": _encode_cursor(next_cursor) if next_cursor else None,
    }
    return ok(data)


def _parse_page_size(raw: str | None, cfg: Any) -> int:
    if not raw:
        return cfg.page_size_default
    from app.envelope import _parse_int

    value = _parse_int(raw)
    if value is None or value < 1:
        return cfg.page_size_default
    if value > cfg.page_size_max:
        return cfg.page_size_max
    return value


def _format_rfc3339_nano(value: Any) -> str:
    local = value.astimezone(TIME_LOCATION)
    base = local.replace(microsecond=0).strftime("%Y-%m-%dT%H:%M:%S")
    fraction = ""
    if local.microsecond:
        fraction = "." + f"{local.microsecond:06d}".rstrip("0")
    return base + fraction + _offset(local)


def _encode_cursor(cursor: tuple[Any, int]) -> str:
    raw = _format_rfc3339_nano(from_db(cursor[0])) + "|" + str(cursor[1])
    return base64.urlsafe_b64encode(raw.encode("utf-8")).decode("ascii").rstrip("=")


def _decode_cursor(value: str) -> tuple[Any, int]:
    try:
        raw = base64.urlsafe_b64decode(value + "=" * (-len(value) % 4))
    except (binascii.Error, ValueError) as exc:
        raise invalid() from exc
    if base64.urlsafe_b64encode(raw).decode("ascii").rstrip("=") != value:
        raise invalid()
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError as exc:
        raise invalid() from exc
    parts = text.split("|", 1)
    if len(parts) != 2:
        raise invalid()
    from app.envelope import _parse_int, parse_rfc3339

    created_at = parse_rfc3339(parts[0])
    if created_at is None:
        raise invalid()
    cursor_id = _parse_int(parts[1])
    if cursor_id is None or cursor_id < 1:
        raise invalid()
    return to_db(created_at), cursor_id
