"""题目浏览、管理、标签与用例整体覆盖，行为对齐 packages/oj-go/internal/problem。"""

from __future__ import annotations

from typing import Any

from app import constants
from app.auth import deps
from app.db.store import Duplicate, NotFound, Stale
from app.envelope import (
    ApiError,
    JsonBody,
    byte_length,
    invalid,
    null_ok,
    now,
    ok,
    parse_int64_query,
    parse_page,
    parse_path_id,
    rune_length,
    to_db,
)
from app.schemas import dto


def _problem_status_db(name: str) -> int | None:
    return constants.PROBLEM_STATUS_DB.get(name)


def _difficulty_db(name: str) -> int | None:
    return constants.DIFFICULTY_DB.get(name)


def list_problems(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    cfg = rt.config
    page, page_size = parse_page(
        request.query_params.get("page"),
        request.query_params.get("pageSize"),
        cfg.page_size_default,
        cfg.page_size_max,
    )
    user, _ = deps.authenticate(rt, request, False)
    admin = bool(user) and user["role"] == constants.ROLE_ADMIN
    user_id = user["id"] if user else 0

    keyword = (request.query_params.get("keyword") or "").strip()
    if byte_length(keyword) > 100:
        raise ApiError(constants.CODE_INVALID_PARAM)

    difficulty: int | None = None
    raw_difficulty = request.query_params.get("difficulty")
    if raw_difficulty:
        value = _difficulty_db(raw_difficulty)
        if value is None:
            raise ApiError(constants.CODE_INVALID_PARAM)
        difficulty = value

    tag_id = parse_int64_query(request.query_params.get("tagId"))

    status: int | None = None
    raw_status = request.query_params.get("status")
    if raw_status and admin:
        value = _problem_status_db(raw_status)
        if value is None:
            raise ApiError(constants.CODE_INVALID_PARAM)
        status = value

    items, total = rt.store.list_problems(
        keyword, difficulty, tag_id, status, page, page_size, user_id, admin
    )
    return ok(
        {
            "page": page,
            "pageSize": page_size,
            "total": total,
            "items": [dto.problem_summary(item) for item in items],
        }
    )


def get_problem(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    problem_id = parse_path_id(request.path_params.get("id"))
    user, _ = deps.authenticate(rt, request, False)
    user_id = user["id"] if user else 0
    admin = bool(user) and user["role"] == constants.ROLE_ADMIN
    try:
        problem = rt.store.get_problem_with_favorite(problem_id, user_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    if not admin and problem["status"] != constants.PROBLEM_PUBLISHED:
        raise ApiError(constants.CODE_NOT_FOUND)
    if admin and problem["status"] != constants.PROBLEM_PUBLISHED:
        request.state.extra_headers = {"Cache-Control": "no-store"}
    problem["tags"] = rt.store.load_problem_tags(problem["id"])
    return ok(dto.problem_detail(problem))


def _build_problem(
    payload: JsonBody, existing: dict[str, Any] | None
) -> dict[str, Any]:
    title = payload.get_str("title").strip()
    if title == "" or rune_length(title) > 100:
        raise invalid()
    difficulty = _difficulty_db(payload.get_str("difficulty"))
    if difficulty is None:
        raise invalid()
    description = payload.get_str("description")
    if description == "":
        raise invalid()

    problem = {
        "title": title,
        "difficulty": difficulty,
        "description": description,
        "input_desc": None,
        "output_desc": None,
        "sample_input": None,
        "sample_output": None,
        "hint": None,
        "time_limit_ms": 1000,
        "memory_limit_mb": 256,
    }
    if existing is not None:
        problem = dict(existing)
    problem["title"] = title
    problem["difficulty"] = difficulty
    problem["description"] = description

    for key, field in (
        ("inputDesc", "input_desc"),
        ("outputDesc", "output_desc"),
        ("sampleInput", "sample_input"),
        ("sampleOutput", "sample_output"),
        ("hint", "hint"),
    ):
        present, value = payload.get_nullable_str(key)
        if present:
            problem[field] = value

    present, time_limit = payload.get_optional_int("timeLimitMs")
    if present:
        if time_limit is None or time_limit < 1:
            raise invalid()
        problem["time_limit_ms"] = time_limit
    present, memory_limit = payload.get_optional_int("memoryLimitMb")
    if present:
        if memory_limit is None or memory_limit < 1:
            raise invalid()
        problem["memory_limit_mb"] = memory_limit
    return problem


UPSERT_FIELDS = (
    "title",
    "difficulty",
    "description",
    "inputDesc",
    "outputDesc",
    "sampleInput",
    "sampleOutput",
    "hint",
    "timeLimitMs",
    "memoryLimitMb",
)


def admin_create(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_admin(rt, request)
    payload = JsonBody.parse(body, UPSERT_FIELDS + ("version",))
    problem = _build_problem(payload, None)
    problem_id = rt.store.create_problem(problem, user["id"])
    created = rt.store.get_problem(problem_id)
    created["tags"] = []
    return ok(dto.problem_detail(created))


def admin_update(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    problem_id = parse_path_id(request.path_params.get("id"))
    payload = JsonBody.parse(body, UPSERT_FIELDS + ("version",))
    present, version = payload.get_optional_int("version")
    if not present or version is None or version < 1:
        raise invalid()
    try:
        existing = rt.store.get_problem(problem_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    if existing["version"] != version:
        raise ApiError(constants.CODE_VERSION_CONFLICT)
    problem = _build_problem(payload, existing)
    problem["id"] = problem_id
    problem["version"] = version
    try:
        rt.store.update_problem(problem)
    except Stale as exc:
        try:
            rt.store.get_problem(problem_id)
        except NotFound:
            raise ApiError(constants.CODE_NOT_FOUND) from exc
        raise ApiError(constants.CODE_VERSION_CONFLICT) from exc
    updated = rt.store.get_problem(problem_id)
    updated["tags"] = rt.store.load_problem_tags(problem_id)
    return ok(dto.problem_detail(updated))


def _missing_fields(problem: dict[str, Any]) -> list[str]:
    missing: list[str] = []
    if (problem["title"] or "").strip() == "":
        missing.append("title")
    if (problem["description"] or "").strip() == "":
        missing.append("description")
    if problem["input_desc"] is None or problem["input_desc"].strip() == "":
        missing.append("inputDesc")
    if problem["output_desc"] is None or problem["output_desc"].strip() == "":
        missing.append("outputDesc")
    if problem["sample_input"] is None or problem["sample_input"].strip() == "":
        missing.append("sampleInput")
    if problem["sample_output"] is None or problem["sample_output"].strip() == "":
        missing.append("sampleOutput")
    if problem["time_limit_ms"] < 1:
        missing.append("timeLimitMs")
    if problem["memory_limit_mb"] < 1:
        missing.append("memoryLimitMb")
    if problem["case_count"] < 1:
        missing.append("cases")
    return missing


def admin_publish(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    problem_id = parse_path_id(request.path_params.get("id"))
    try:
        problem = rt.store.get_problem(problem_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    missing = _missing_fields(problem)
    if missing:
        raise ApiError(constants.CODE_STATE_CONFLICT, {"missingFields": missing})
    try:
        rt.store.set_problem_status(problem_id, constants.PROBLEM_PUBLISHED)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    return null_ok()


def admin_unpublish(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    problem_id = parse_path_id(request.path_params.get("id"))
    try:
        problem = rt.store.get_problem(problem_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    if problem["status"] != constants.PROBLEM_PUBLISHED:
        raise ApiError(constants.CODE_STATE_CONFLICT)
    try:
        rt.store.set_problem_status(problem_id, constants.PROBLEM_UNPUBLISHED)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    return null_ok()


def admin_delete(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    problem_id = parse_path_id(request.path_params.get("id"))
    try:
        rt.store.soft_delete_problem(problem_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    return null_ok()


def admin_replace_test_cases(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    problem_id = parse_path_id(request.path_params.get("id"))
    payload = JsonBody.parse(body, ("cases",))
    raw_cases = payload.get_list("cases")
    if len(raw_cases) < 1 or len(raw_cases) > constants.TEST_CASE_MAX_COUNT:
        raise ApiError(constants.CODE_TEST_CASE_INVALID)

    seen: set[int] = set()
    cases: list[dict[str, Any]] = []
    total_bytes = 0
    for raw in raw_cases:
        if not isinstance(raw, dict):
            raise invalid()
        item = JsonBody(raw, ("caseNo", "input", "output"))
        case_no = item.get_int("caseNo")
        text_input = item.get_str("input")
        text_output = item.get_str("output")
        if case_no < 1 or case_no > constants.TEST_CASE_MAX_COUNT or case_no in seen:
            raise ApiError(constants.CODE_TEST_CASE_INVALID)
        seen.add(case_no)
        if (
            byte_length(text_input) > constants.TEST_CASE_ITEM_MAX_BYTES
            or byte_length(text_output) > constants.TEST_CASE_ITEM_MAX_BYTES
        ):
            raise ApiError(constants.CODE_TEST_CASE_INVALID)
        total_bytes += byte_length(text_input) + byte_length(text_output)
        cases.append({"case_no": case_no, "input": text_input, "output": text_output})
    if total_bytes > constants.TEST_CASE_TOTAL_MAX_BYTES:
        raise ApiError(constants.CODE_TEST_CASE_INVALID)

    try:
        updated = rt.store.replace_test_cases(problem_id, cases, total_bytes, to_db(now()))
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    return ok(dto.test_case_meta(updated))


def admin_test_case_meta(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    problem_id = parse_path_id(request.path_params.get("id"))
    try:
        problem = rt.store.get_problem(problem_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    return ok(
        dto.test_case_meta(
            {
                "case_version": problem["case_version"],
                "case_count": problem["case_count"],
                "case_bytes": problem["case_bytes"],
                "case_updated_at": problem["case_updated_at"],
            }
        )
    )


def list_tags(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    return ok([dto.tag(item) for item in rt.store.list_tags()])


def _tag_name(payload: JsonBody) -> str:
    name = payload.get_str("name").strip()
    if name == "" or rune_length(name) > 32:
        raise invalid()
    return name


def admin_create_tag(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    payload = JsonBody.parse(body, ("name",))
    name = _tag_name(payload)
    try:
        tag_id = rt.store.create_tag(name)
    except Duplicate as exc:
        raise ApiError(constants.CODE_NAME_EXISTS) from exc
    return ok(dto.tag(rt.store.get_tag(tag_id)))


def admin_rename_tag(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    tag_id = parse_path_id(request.path_params.get("id"))
    payload = JsonBody.parse(body, ("name",))
    name = _tag_name(payload)
    try:
        rt.store.rename_tag(tag_id, name)
    except Duplicate as exc:
        raise ApiError(constants.CODE_NAME_EXISTS) from exc
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    return ok(dto.tag(rt.store.get_tag(tag_id)))


def admin_delete_tag(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    tag_id = parse_path_id(request.path_params.get("id"))
    try:
        rt.store.delete_tag(tag_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    return null_ok()
