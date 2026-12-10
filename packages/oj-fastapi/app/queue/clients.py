"""Redis 客户端工厂：四个逻辑库分工固定，不混用。"""

from __future__ import annotations

import redis
import redis.asyncio as redis_async

from app.config import Config


def parse_addr(addr: str) -> tuple[str, int]:
    host, _, port = addr.rpartition(":")
    if not host:
        return addr, 6379
    return host, int(port)


def sync_client(cfg: Config, db: int) -> redis.Redis:
    host, port = parse_addr(cfg.redis_addr)
    return redis.Redis(
        host=host,
        port=port,
        db=db,
        password=cfg.redis_password or None,
        decode_responses=True,
        socket_timeout=5,
    )


def async_client(cfg: Config, db: int) -> redis_async.Redis:
    host, port = parse_addr(cfg.redis_addr)
    return redis_async.Redis(
        host=host,
        port=port,
        db=db,
        password=cfg.redis_password or None,
        decode_responses=True,
    )
