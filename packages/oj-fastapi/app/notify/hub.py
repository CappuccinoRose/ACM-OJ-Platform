"""本实例内的 WS 连接与 publicId 订阅关系，以及 Redis Pub/Sub 订阅循环。"""

from __future__ import annotations

import asyncio
import json
import logging
from typing import Any

from app import constants

log = logging.getLogger(__name__)


class Client:
    """一条 WebSocket 连接；所有写操作经队列串行化。"""

    def __init__(self, websocket: Any, user_id: int) -> None:
        self.websocket = websocket
        self.user_id = user_id
        self.queue: asyncio.Queue[str] = asyncio.Queue(maxsize=256)

    def push(self, payload: str) -> None:
        try:
            self.queue.put_nowait(payload)
        except asyncio.QueueFull:
            log.warning("ws queue full: user=%s", self.user_id)

    async def writer_loop(self) -> None:
        while True:
            payload = await self.queue.get()
            await self.websocket.send_text(payload)

    async def ping_loop(self) -> None:
        while True:
            await asyncio.sleep(constants.HEARTBEAT_INTERVAL_SECONDS)
            self.push(json.dumps({"type": "ping"}, separators=(",", ":")))


class Hub:
    """维护本实例内连接与 publicId 订阅关系。"""

    def __init__(self) -> None:
        self.clients: set[Client] = set()
        self.subscriptions: dict[str, set[Client]] = {}

    def count(self) -> int:
        return len(self.clients)

    def register(self, client: Client) -> None:
        self.clients.add(client)

    def unregister(self, client: Client) -> None:
        self.clients.discard(client)
        for public_id in list(self.subscriptions):
            members = self.subscriptions[public_id]
            members.discard(client)
            if not members:
                del self.subscriptions[public_id]

    def subscribe(self, client: Client, public_id: str) -> None:
        self.subscriptions.setdefault(public_id, set()).add(client)

    def deliver(self, public_id: str, payload: str) -> None:
        for client in list(self.subscriptions.get(public_id, ())):
            client.push(payload)


class Subscriber:
    """订阅 ws:submission:* 并分发到本机 Hub；断线自动重连。"""

    def __init__(self, client: Any, hub: Hub) -> None:
        self.client = client
        self.hub = hub

    async def run(self) -> None:
        prefix = "ws:submission:"
        while True:
            pubsub = self.client.pubsub()
            try:
                await pubsub.psubscribe(prefix + "*")
                async for message in pubsub.listen():
                    if message.get("type") != "pmessage":
                        continue
                    channel = message.get("channel") or ""
                    if len(channel) <= len(prefix):
                        continue
                    self.hub.deliver(channel[len(prefix):], message.get("data") or "")
            except asyncio.CancelledError:
                raise
            except Exception as exc:
                log.warning("ws subscriber error: %s", exc)
                await asyncio.sleep(1)
            finally:
                try:
                    await pubsub.close()
                except Exception:  # 关闭失败不影响重连
                    pass
