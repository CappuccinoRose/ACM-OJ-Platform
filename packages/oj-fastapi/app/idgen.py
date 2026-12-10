"""Snowflake 内部编号与 ULID 对外编号，口径对齐 packages/oj-go/internal/idgen。"""

from __future__ import annotations

import secrets
import threading
import time

WORKER_BITS = 10
SEQUENCE_BITS = 12
MAX_WORKER = (1 << WORKER_BITS) - 1
MAX_SEQUENCE = (1 << SEQUENCE_BITS) - 1
SNOW_EPOCH = 1704038400000  # 2024-01-01T00:00:00Z

CROCKFORD = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"


class Snowflake:
    """64 位整数编号；workerId 由环境注入，时钟回拨直接报错。"""

    def __init__(self, worker_id: int) -> None:
        if worker_id < 0 or worker_id > MAX_WORKER:
            raise ValueError("snowflake worker id must be between 0 and 1023")
        self.worker_id = worker_id
        self.last_ms = 0
        self.sequence = 0
        self._lock = threading.Lock()

    def next_id(self) -> int:
        with self._lock:
            now = int(time.time() * 1000)
            if now < self.last_ms:
                raise RuntimeError("snowflake clock moved backwards")
            if now == self.last_ms:
                self.sequence = (self.sequence + 1) & MAX_SEQUENCE
                while self.sequence == 0 and now <= self.last_ms:
                    now = int(time.time() * 1000)
            else:
                self.sequence = 0
            self.last_ms = now
            return (
                ((now - SNOW_EPOCH) << (WORKER_BITS + SEQUENCE_BITS))
                | (self.worker_id << SEQUENCE_BITS)
                | self.sequence
            )


def new_ulid() -> str:
    """26 字符 Crockford Base32（48 位时间 + 80 位随机）。"""

    milliseconds = int(time.time() * 1000)
    value = bytearray(16)
    value[0] = (milliseconds >> 40) & 0xFF
    value[1] = (milliseconds >> 32) & 0xFF
    value[2] = (milliseconds >> 24) & 0xFF
    value[3] = (milliseconds >> 16) & 0xFF
    value[4] = (milliseconds >> 8) & 0xFF
    value[5] = milliseconds & 0xFF
    value[6:] = secrets.token_bytes(10)

    number = int.from_bytes(bytes(value), "big")
    chars = ["0"] * 26
    for index in range(25, -1, -1):
        number, remainder = divmod(number, 32)
        chars[index] = CROCKFORD[remainder]
    return "".join(chars)
