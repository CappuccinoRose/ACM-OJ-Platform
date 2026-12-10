"""鉴权：每次请求重查用户，顺序对齐 Go middleware.load。"""

from __future__ import annotations

from typing import Any

from app import constants
from app.db.store import NotFound
from app.envelope import ApiError

BEARER_PREFIX = "Bearer "


def authenticate(
    rt: Any, request: Any, required: bool
) -> tuple[dict[str, Any] | None, dict[str, Any] | None]:
    """返回 (user, claims)；required=False 时失败按匿名处理。"""

    header = request.headers.get("authorization") or ""
    if not header.startswith(BEARER_PREFIX):
        if required:
            raise ApiError(constants.CODE_UNAUTHENTICATED)
        return None, None

    raw = header[len(BEARER_PREFIX):].strip()
    claims = rt.tokens.parse(raw, "access")
    if claims is None:
        if required:
            raise ApiError(constants.CODE_UNAUTHENTICATED)
        return None, None

    if rt.tokens.blacklisted(claims.get("jti") or ""):
        if required:
            raise ApiError(constants.CODE_UNAUTHENTICATED)
        return None, None

    try:
        user = rt.store.get_user_by_id(int(claims.get("userId") or 0))
    except NotFound:
        if required:
            raise ApiError(constants.CODE_UNAUTHENTICATED)
        return None, None

    if user["token_version"] != claims.get("tokenVersion"):
        if required:
            raise ApiError(constants.CODE_TOKEN_VERSION_STALE)
        return None, None

    if user["status"] == constants.USER_DISABLED:
        if required:
            raise ApiError(constants.CODE_ACCOUNT_DISABLED)
        return None, None

    return user, claims


def require_user(rt: Any, request: Any) -> dict[str, Any]:
    user, _ = authenticate(rt, request, True)
    assert user is not None
    return user


def require_admin(rt: Any, request: Any) -> dict[str, Any]:
    user = require_user(rt, request)
    if user["role"] != constants.ROLE_ADMIN:
        raise ApiError(constants.CODE_ADMIN_REQUIRED)
    return user
