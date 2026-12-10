"""JWT 签发、校验与登出黑名单，对齐 packages/oj-go/internal/auth/token.go。"""

from __future__ import annotations

import logging
import secrets
import time
from typing import Any

import jwt

from app.config import Config

log = logging.getLogger(__name__)

TOKEN_TYPE_ACCESS = "access"
TOKEN_TYPE_REFRESH = "refresh"

BLACKLIST_PREFIX = "auth:blacklist:"


class TokenManager:
    """HS256 令牌；payload 含 userId、role、tokenVersion、type、jti、sub、iat、exp。"""

    def __init__(self, cfg: Config, cache: Any) -> None:
        self.secret = cfg.jwt_secret
        self.access_ttl = cfg.jwt_access_ttl
        self.refresh_ttl = cfg.jwt_refresh_ttl
        self.cache = cache

    def issue(self, user: dict[str, Any]) -> dict[str, Any]:
        access = self._sign(user, TOKEN_TYPE_ACCESS, self.access_ttl)
        refresh = self._sign(user, TOKEN_TYPE_REFRESH, self.refresh_ttl)
        return {
            "accessToken": access,
            "refreshToken": refresh,
            "expiresIn": self.access_ttl,
        }

    def _sign(self, user: dict[str, Any], token_type: str, ttl: int) -> str:
        now = int(time.time())
        claims = {
            "userId": int(user["id"]),
            "role": int(user["role"]),
            "tokenVersion": int(user["token_version"]),
            "type": token_type,
            "jti": secrets.token_hex(16),
            "sub": str(user["id"]),
            "iat": now,
            "exp": now + ttl,
        }
        return jwt.encode(claims, self.secret, algorithm="HS256")

    def parse(self, raw: str, expected_type: str) -> dict[str, Any] | None:
        if not raw:
            return None
        try:
            claims = jwt.decode(
                raw,
                self.secret,
                algorithms=["HS256"],
                options={"require": ["exp"], "verify_exp": True},
            )
        except jwt.PyJWTError:
            return None
        if claims.get("type") != expected_type:
            return None
        return claims

    def logout(self, claims: dict[str, Any]) -> None:
        jti = claims.get("jti") or ""
        if not jti:
            return
        remaining = int(claims.get("exp", 0)) - int(time.time())
        if remaining <= 0:
            return
        self.cache.set(BLACKLIST_PREFIX + jti, "1", ex=remaining)

    def blacklisted(self, jti: str) -> bool:
        if not jti:
            return False
        try:
            return bool(self.cache.exists(BLACKLIST_PREFIX + jti))
        except Exception as exc:  # Redis 异常按未拉黑处理，与 Go 一致
            log.warning("blacklist check failed: %s", exc)
            return False
