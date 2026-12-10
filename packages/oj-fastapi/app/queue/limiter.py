"""提交限流：Redis 有序集合滑动窗口，Lua 与 Go 完全一致（每用户 1 次/秒）。"""

from __future__ import annotations

import logging
import secrets
import time
from typing import Any

from app import constants

log = logging.getLogger(__name__)

SLIDING_WINDOW_SCRIPT = """
local key = KEYS[1]
local now = tonumber(ARGV[1])
local member = ARGV[2]
local limit = tonumber(ARGV[3])
local window = tonumber(ARGV[4])
redis.call('ZREMRANGEBYSCORE', key, 0, now - window)
local count = redis.call('ZCARD', key)
if count >= limit then
  local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
  local retry = window
  if oldest[2] then
    retry = window - (now - tonumber(oldest[2]))
  end
  if retry < 0 then retry = 0 end
  return {0, retry}
end
redis.call('ZADD', key, now, member)
redis.call('PEXPIRE', key, window * 2)
return {1, 0}
"""


class Limiter:
    """按用户限流；客户端必须指向 Redis 限流逻辑库。"""

    def __init__(self, client: Any) -> None:
        self.client = client
        self.script = client.register_script(SLIDING_WINDOW_SCRIPT)

    def allow(self, user_id: int) -> tuple[bool, int]:
        now_ms = int(time.time() * 1000)
        member = f"{user_id}:{now_ms}:{secrets.token_hex(4)}"
        try:
            raw = self.script(
                keys=["rate:submit:" + str(user_id)],
                args=[now_ms, member, constants.SUBMIT_RATE_PER_SECOND, 1000],
            )
        except Exception as exc:  # 限流不可用时放行，与 Go 行为一致
            log.warning("submit rate limit unavailable: user=%s err=%s", user_id, exc)
            return True, 0
        if not isinstance(raw, (list, tuple)) or len(raw) != 2:
            return False, 0
        return int(raw[0]) == 1, int(raw[1])
