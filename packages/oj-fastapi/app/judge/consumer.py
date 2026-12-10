"""结果流消费：条件回写终态并累加统计，行为对齐 packages/oj-go/internal/judge。"""

from __future__ import annotations

import asyncio
import json
import logging
import os
from typing import Any

from app import constants
from app.envelope import parse_parseable_time, to_db

log = logging.getLogger(__name__)


class Consumer:
    """从 judge:results:<owner> 消费并写终态。"""

    def __init__(
        self,
        store: Any,
        publisher_client: Any,
        queue_client: Any,
        hub: Any,
        owner: str,
        judge_detail_max: int,
    ) -> None:
        self.store = store
        self.publisher_client = publisher_client
        self.client = queue_client
        self.hub = hub
        self.owner = owner
        self.judge_detail_max = judge_detail_max
        self.name = f"{os.uname().nodename if hasattr(os, 'uname') else os.environ.get('COMPUTERNAME', 'host')}-{os.getpid()}"
        self.stream = constants.result_stream(owner)
        self.group = constants.result_group(owner)

    async def run(self) -> None:
        await self.ensure_group()
        log.info(
            "result consumer started: stream=%s group=%s consumer=%s",
            self.stream,
            self.group,
            self.name,
        )
        while True:
            try:
                response = await self.client.xreadgroup(
                    self.group, self.name, {self.stream: ">"}, count=10, block=2000
                )
            except asyncio.CancelledError:
                raise
            except Exception as exc:
                if "NOGROUP" in str(exc):
                    await self.ensure_group()
                else:
                    log.warning("result xreadgroup failed: %s", exc)
                await asyncio.sleep(1)
                continue
            if not response:
                continue
            for _stream, messages in response:
                for message_id, fields in messages:
                    await self.handle(message_id, fields)

    async def ensure_group(self) -> None:
        try:
            await self.client.xgroup_create(self.stream, self.group, id="0", mkstream=True)
        except Exception as exc:
            if "BUSYGROUP" not in str(exc):
                log.warning(
                    "result consumer group create failed: stream=%s err=%s", self.stream, exc
                )

    async def handle(self, message_id: str, fields: dict[str, str]) -> None:
        raw = fields.get("payload")
        if not isinstance(raw, str) or raw == "":
            log.warning("result message missing payload: id=%s", message_id)
            await self.ack(message_id)
            return
        try:
            result = json.loads(raw)
        except ValueError as exc:
            log.warning("result message invalid json: id=%s err=%s", message_id, exc)
            await self.ack(message_id)
            return
        if not isinstance(result, dict):
            await self.ack(message_id)
            return

        public_id = result.get("publicId") or ""
        status_text = result.get("status") or ""
        started_text = result.get("startedAt") or ""

        if status_text == "" and started_text != "":
            started_at = parse_parseable_time(started_text)
            try:
                await asyncio.to_thread(
                    self.store.mark_judging, public_id, to_db(started_at)
                )
            except Exception as exc:
                log.warning("mark judging failed: public_id=%s err=%s", public_id, exc)
                return
            await self.ack(message_id)
            return

        status = constants.SUBMISSION_STATUS_DB.get(status_text)
        if status is None or not constants.is_terminal_submission(status):
            log.warning(
                "result message invalid status: public_id=%s status=%s", public_id, status_text
            )
            await self.ack(message_id)
            return

        detail_json = _marshal_details(result.get("details"), self.judge_detail_max)
        error_message = None
        raw_error = result.get("errorMessage")
        if isinstance(raw_error, str) and raw_error != "":
            error_message = _truncate(raw_error, constants.ERROR_MESSAGE_MAX_CHARS)
        finished_at = parse_parseable_time(result.get("finishedAt") or "")

        try:
            applied = await asyncio.to_thread(
                self.store.apply_result,
                public_id,
                status,
                int(result.get("judgeTimeMs") or 0),
                int(result.get("judgeMemoryKb") or 0),
                error_message,
                detail_json,
                to_db(finished_at),
            )
        except Exception as exc:
            log.warning("apply result failed: public_id=%s err=%s", public_id, exc)
            return
        if not applied:
            log.info(
                "duplicate or already terminal result ignored: public_id=%s status=%s",
                public_id,
                status_text,
            )
            await self.ack(message_id)
            return

        submission_id = int(result.get("submissionId") or 0)
        if submission_id > 0:
            try:
                await self.client.srem(constants.queued_set(self.owner), submission_id)
            except Exception as exc:
                log.warning("queued set cleanup failed: id=%s err=%s", submission_id, exc)

        payload = json.dumps(
            {
                "type": "result",
                "publicId": public_id,
                "status": status_text,
                "judgeTimeMs": int(result.get("judgeTimeMs") or 0),
                "judgeMemoryKb": int(result.get("judgeMemoryKb") or 0),
            },
            separators=(",", ":"),
        )
        try:
            await self.publisher_client.publish(constants.ws_channel(public_id), payload)
        except Exception as exc:
            # 推送失败不影响回写，由前端轮询兜底。
            log.warning("publish ws result failed: public_id=%s err=%s", public_id, exc)

        await self.ack(message_id)

    async def ack(self, message_id: str) -> None:
        try:
            await self.client.xack(self.stream, self.group, message_id)
        except Exception as exc:
            log.warning("result xack failed: id=%s err=%s", message_id, exc)


def _marshal_details(details: Any, max_items: int) -> str | None:
    if not isinstance(details, list) or not details:
        return None
    items = details[:max_items] if max_items > 0 else details
    return json.dumps(items, separators=(",", ":"))


def _truncate(value: str, max_runes: int) -> str:
    if len(value) <= max_runes:
        return value
    return value[:max_runes]
