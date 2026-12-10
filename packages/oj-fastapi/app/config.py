"""运行期配置：口径对齐 design.md §3.6 与 packages/oj-go/internal/config。"""

import os
from dataclasses import dataclass


def _env(key: str, fallback: str) -> str:
    value = os.environ.get(key, "")
    return value if value != "" else fallback


def _env_int(key: str, fallback: int) -> int:
    raw = os.environ.get(key, "")
    if raw == "":
        return fallback
    try:
        return int(raw)
    except ValueError:
        return fallback


@dataclass(frozen=True)
class Config:
    """单体后端运行期配置。"""

    port: str
    owner: str

    db_host: str
    db_port: str
    db_name: str
    db_user: str
    db_password: str
    db_max_open: int
    db_max_idle: int

    redis_addr: str
    redis_password: str
    redis_db_cache: int
    redis_db_queue: int
    redis_db_limit: int
    redis_db_pubsub: int

    jwt_secret: str
    jwt_access_ttl: int
    jwt_refresh_ttl: int
    snowflake_worker_id: int

    page_size_default: int
    page_size_max: int
    judge_detail_max: int
    code_max_bytes: int


def load() -> Config:
    """读取环境变量并给出开发默认值。"""

    return Config(
        port=_env("PORT", "8083"),
        owner=_env("BACKEND_TARGET", "fastapi"),
        db_host=_env("DB_HOST", "127.0.0.1"),
        db_port=_env("DB_PORT", "3306"),
        db_name=_env("DB_NAME", "oj"),
        db_user=_env("DB_USER", "oj_app"),
        db_password=_env("DB_PASSWORD", "dev_app_password"),
        db_max_open=_env_int("DB_MAX_OPEN", 30),
        db_max_idle=_env_int("DB_MAX_IDLE", 10),
        redis_addr=_env("REDIS_ADDR", "127.0.0.1:6379"),
        redis_password=_env("REDIS_PASSWORD", ""),
        redis_db_cache=_env_int("REDIS_DB_CACHE", 0),
        redis_db_queue=_env_int("REDIS_DB_QUEUE", 1),
        redis_db_limit=_env_int("REDIS_DB_LIMIT", 2),
        redis_db_pubsub=_env_int("REDIS_DB_PUBSUB", 3),
        jwt_secret=_env("JWT_SECRET", "dev-only-change-me"),
        jwt_access_ttl=_env_int("JWT_ACCESS_TTL", 900),
        jwt_refresh_ttl=_env_int("JWT_REFRESH_TTL", 604800),
        snowflake_worker_id=_env_int("SNOWFLAKE_WORKER_ID", 3),
        page_size_default=_env_int("PAGE_SIZE_DEFAULT", 20),
        page_size_max=_env_int("PAGE_SIZE_MAX", 100),
        judge_detail_max=_env_int("JUDGE_DETAIL_MAX_ITEMS", 50),
        code_max_bytes=_env_int("CODE_MAX_BYTES", 65536),
    )
