"""一次性 WS 票据：Redis 缓存逻辑库，60 秒有效、使用即删除。"""

from __future__ import annotations

import logging
import secrets
from typing import Any

from app import constants

log = logging.getLogger(__name__)

CONSUME_SCRIPT = """
local value = redis.call('GET', KEYS[1])
if value then
  redis.call('DEL', KEYS[1])
end
return value
"""


class TicketStore:
    def __init__(self, client: Any) -> None:
        self.client = client
        self.script = client.register_script(CONSUME_SCRIPT)

    def issue(self, user_id: int) -> tuple[str, int]:
        ticket = secrets.token_hex(24)
        self.client.set(
            "ws:ticket:" + ticket,
            str(user_id),
            ex=constants.WS_TICKET_TTL_SECONDS,
        )
        return ticket, constants.WS_TICKET_TTL_SECONDS

    def consume(self, ticket: str) -> int | None:
        if not ticket:
            return None
        try:
            value = self.script(keys=["ws:ticket:" + ticket])
        except Exception as exc:
            log.warning("ws ticket consume failed: %s", exc)
            return None
        if not isinstance(value, str) or value == "":
            return None
        try:
            return int(value)
        except ValueError:
            return None
