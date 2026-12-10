"""进程级依赖装配：配置、存储、Redis、编号、令牌、队列与后台消费者。"""

from __future__ import annotations

import logging
from typing import Any

from app.auth.tokens import TokenManager
from app.config import Config, load as load_config
from app.db.engine import create_db_engine
from app.db.store import Store
from app.idgen import Snowflake
from app.judge.consumer import Consumer
from app.notify.hub import Hub, Subscriber
from app.queue import clients
from app.queue.limiter import Limiter
from app.queue.publisher import Publisher
from app.queue.ticket import TicketStore

log = logging.getLogger(__name__)


class Runtime:
    def __init__(self) -> None:
        self.config: Config = load_config()
        cfg = self.config
        self.engine = create_db_engine(cfg)
        self.store = Store(self.engine)

        self.cache_client = clients.sync_client(cfg, cfg.redis_db_cache)
        self.queue_client = clients.sync_client(cfg, cfg.redis_db_queue)
        self.limit_client = clients.sync_client(cfg, cfg.redis_db_limit)
        self.pubsub_client = clients.sync_client(cfg, cfg.redis_db_pubsub)
        self.async_queue = clients.async_client(cfg, cfg.redis_db_queue)
        self.async_pubsub = clients.async_client(cfg, cfg.redis_db_pubsub)

        self.snowflake = Snowflake(cfg.snowflake_worker_id)
        self.tokens = TokenManager(cfg, self.cache_client)
        self.limiter = Limiter(self.limit_client)
        self.publisher = Publisher(self.queue_client, cfg.owner)
        self.tickets = TicketStore(self.cache_client)
        self.hub = Hub()
        self.subscriber = Subscriber(self.async_pubsub, self.hub)
        self.consumer = Consumer(
            self.store,
            self.async_pubsub,
            self.async_queue,
            self.hub,
            cfg.owner,
            cfg.judge_detail_max,
        )

    def log_startup(self) -> None:
        cfg = self.config
        log.info(
            "oj-fastapi config: owner=%s db=%s:%s/%s redis=%s",
            cfg.owner,
            cfg.db_host,
            cfg.db_port,
            cfg.db_name,
            cfg.redis_addr,
        )

    async def close(self) -> None:
        for client in (self.async_queue, self.async_pubsub):
            try:
                await client.aclose()
            except Exception:  # 关闭失败不影响退出
                pass
        for client in (
            self.cache_client,
            self.queue_client,
            self.limit_client,
            self.pubsub_client,
        ):
            try:
                client.close()
            except Exception:
                pass
        self.engine.dispose()


_runtime: Runtime | None = None


def set_runtime(value: Runtime) -> None:
    global _runtime
    _runtime = value


def get_runtime() -> Any:
    return _runtime
