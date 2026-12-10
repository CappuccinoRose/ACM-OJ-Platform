"""注册、登录、刷新、登出；密码 bcrypt cost 12。"""

from __future__ import annotations

import logging
import re
from typing import Any

import bcrypt

from app import constants
from app.auth import deps
from app.auth.tokens import TOKEN_TYPE_REFRESH
from app.db.store import Duplicate, NotFound
from app.envelope import ApiError, JsonBody, byte_length, null_ok, ok, now
from app.schemas import dto

log = logging.getLogger(__name__)

USERNAME_PATTERN = re.compile(r"^[A-Za-z0-9_]{3,32}$")
BCRYPT_ROUNDS = 12


def hash_password(password: str) -> str:
    return bcrypt.hashpw(password.encode("utf-8"), bcrypt.gensalt(rounds=BCRYPT_ROUNDS)).decode(
        "utf-8"
    )


def verify_password(password_hash: str, password: str) -> bool:
    if not password_hash:
        return False
    try:
        return bcrypt.checkpw(password.encode("utf-8"), password_hash.encode("utf-8"))
    except ValueError:
        return False


def register(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    payload = JsonBody.parse(body, ("username", "password"))
    username = payload.get_str("username").strip()
    password = payload.get_str("password")
    password_bytes = byte_length(password)
    if not USERNAME_PATTERN.match(username) or password_bytes < 8 or password_bytes > 64:
        raise ApiError(constants.CODE_INVALID_PARAM)

    password_hash = hash_password(password)
    try:
        user_id = rt.store.create_user(username, password_hash)
    except Duplicate as exc:
        raise ApiError(constants.CODE_NAME_EXISTS) from exc
    user = rt.store.get_user_by_id(user_id)
    return ok(dto.user_profile(user))


def login(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    payload = JsonBody.parse(body, ("username", "password"))
    username = payload.get_str("username").strip()
    password = payload.get_str("password")
    if (
        username == ""
        or byte_length(username) > 32
        or password == ""
        or byte_length(password) > 64
    ):
        raise ApiError(constants.CODE_INVALID_PARAM)

    try:
        user = rt.store.get_user_by_username(username)
    except NotFound as exc:
        raise ApiError(constants.CODE_BAD_CREDENTIALS) from exc
    if not verify_password(user["password_hash"], password):
        raise ApiError(constants.CODE_BAD_CREDENTIALS)
    if user["status"] == constants.USER_DISABLED:
        raise ApiError(constants.CODE_ACCOUNT_DISABLED)

    tokens = rt.tokens.issue(user)
    rt.store.touch_login(user["id"])
    user["last_login_at"] = now()
    data = dict(tokens)
    data["user"] = dto.user_profile(user)
    return ok(data)


def refresh(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    payload = JsonBody.parse(body, ("refreshToken",))
    refresh_token = payload.get_str("refreshToken")
    if len(refresh_token) < 16:
        raise ApiError(constants.CODE_INVALID_PARAM)

    claims = rt.tokens.parse(refresh_token, TOKEN_TYPE_REFRESH)
    if claims is None:
        raise ApiError(constants.CODE_UNAUTHENTICATED)
    try:
        user = rt.store.get_user_by_id(int(claims.get("userId") or 0))
    except NotFound as exc:
        raise ApiError(constants.CODE_UNAUTHENTICATED) from exc
    if user["token_version"] != claims.get("tokenVersion"):
        raise ApiError(constants.CODE_TOKEN_VERSION_STALE)
    if user["status"] == constants.USER_DISABLED:
        raise ApiError(constants.CODE_ACCOUNT_DISABLED)
    return ok(rt.tokens.issue(user))


def logout(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user, claims = deps.authenticate(rt, request, True)
    assert user is not None and claims is not None
    rt.tokens.logout(claims)
    return null_ok()
