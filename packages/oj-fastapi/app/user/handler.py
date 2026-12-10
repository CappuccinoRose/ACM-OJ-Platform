"""用户、收藏与后台用户接口，行为对齐 packages/oj-go/internal/user。"""

from __future__ import annotations

from typing import Any

from app import constants
from app.auth import deps
from app.auth.handler import hash_password, verify_password
from app.db.store import NotFound
from app.envelope import (
    ApiError,
    JsonBody,
    byte_length,
    null_ok,
    ok,
    parse_page,
    parse_path_id,
)
from app.schemas import dto


def me(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_user(rt, request)
    fresh = rt.store.get_user_by_id(user["id"])
    return ok(dto.user_profile(fresh))


def change_password(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_user(rt, request)
    payload = JsonBody.parse(body, ("oldPassword", "newPassword"))
    old_password = payload.get_str("oldPassword")
    new_password = payload.get_str("newPassword")
    new_length = byte_length(new_password)
    if old_password == "" or new_length < 8 or new_length > 64:
        raise ApiError(constants.CODE_INVALID_PARAM)
    if not verify_password(user["password_hash"], old_password):
        raise ApiError(constants.CODE_BAD_CREDENTIALS)
    rt.store.change_password(user["id"], hash_password(new_password))
    return null_ok()


def favorite(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_user(rt, request)
    problem_id = parse_path_id(request.path_params.get("id"))
    try:
        problem = rt.store.get_problem(problem_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    if problem["status"] != constants.PROBLEM_PUBLISHED:
        raise ApiError(constants.CODE_NOT_FOUND)
    rt.store.add_favorite(user["id"], problem_id)
    return null_ok()


def unfavorite(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_user(rt, request)
    problem_id = parse_path_id(request.path_params.get("id"))
    try:
        rt.store.get_problem(problem_id)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    rt.store.remove_favorite(user["id"], problem_id)
    return null_ok()


def favorites(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_user(rt, request)
    cfg = rt.config
    page, page_size = parse_page(
        request.query_params.get("page"),
        request.query_params.get("pageSize"),
        cfg.page_size_default,
        cfg.page_size_max,
    )
    items, total = rt.store.list_favorites(user["id"], page, page_size)
    summaries = []
    for item in items:
        summary = dto.problem_summary(item)
        summary["favorited"] = True
        summaries.append(summary)
    return ok({"page": page, "pageSize": page_size, "total": total, "items": summaries})


def stats(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_user(rt, request)
    fresh = rt.store.get_user_by_id(user["id"])
    return ok({"submitCount": fresh["submit_count"], "solvedCount": fresh["solved_count"]})


def admin_list(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    cfg = rt.config
    page, page_size = parse_page(
        request.query_params.get("page"),
        request.query_params.get("pageSize"),
        cfg.page_size_default,
        cfg.page_size_max,
    )
    keyword = (request.query_params.get("keyword") or "").strip()
    if byte_length(keyword) > 100:
        raise ApiError(constants.CODE_INVALID_PARAM)

    status: int | None = None
    raw_status = request.query_params.get("status")
    if raw_status:
        value = _user_status_db(raw_status)
        if value is None:
            raise ApiError(constants.CODE_INVALID_PARAM)
        status = value

    role: int | None = None
    raw_role = request.query_params.get("role")
    if raw_role:
        if raw_role == "USER":
            role = constants.ROLE_USER
        elif raw_role == "ADMIN":
            role = constants.ROLE_ADMIN
        else:
            raise ApiError(constants.CODE_INVALID_PARAM)

    users, total = rt.store.list_users(keyword, status, role, page, page_size)
    return ok(
        {
            "page": page,
            "pageSize": page_size,
            "total": total,
            "items": [dto.user_profile(item) for item in users],
        }
    )


def admin_update_status(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    actor = deps.require_admin(rt, request)
    user_id = parse_path_id(request.path_params.get("id"))
    if user_id == actor["id"]:
        raise ApiError(constants.CODE_STATE_CONFLICT)
    payload = JsonBody.parse(body, ("status",))
    status = _user_status_db(payload.get_str("status"))
    if status is None:
        raise ApiError(constants.CODE_INVALID_PARAM)
    try:
        rt.store.update_user_status(user_id, status)
    except NotFound as exc:
        raise ApiError(constants.CODE_NOT_FOUND) from exc
    return null_ok()


def _user_status_db(name: str) -> int | None:
    if name == "ACTIVE":
        return constants.USER_ACTIVE
    if name == "DISABLED":
        return constants.USER_DISABLED
    return None
