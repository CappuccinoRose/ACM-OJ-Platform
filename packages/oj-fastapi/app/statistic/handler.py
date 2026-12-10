"""统计接口，行为对齐 packages/oj-go/internal/statistic。"""

from __future__ import annotations

import logging
from typing import Any

from app import constants
from app.auth import deps
from app.envelope import format_time, now, ok, parse_page, parse_rfc3339
from app.schemas import dto

log = logging.getLogger(__name__)


def overview(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    stats = rt.store.overview()
    rate = 0.0
    if stats["submission_count"] > 0:
        rate = stats["accepted_submission_count"] / stats["submission_count"]
    return ok(
        {
            "userCount": stats["user_count"],
            "problemCount": stats["problem_count"],
            "submissionCount": stats["submission_count"],
            "acceptedSubmissionCount": stats["accepted_submission_count"],
            "acceptanceRate": rate,
            "difficultyDistribution": {
                "EASY": stats["easy_count"],
                "MEDIUM": stats["medium_count"],
                "HARD": stats["hard_count"],
            },
        }
    )


def health(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    client = rt.queue_client
    owner = rt.config.owner

    status = "UP"
    backlog = 0
    try:
        client.ping()
    except Exception as exc:
        log.warning("redis ping failed: %s", exc)
        status = "DOWN"
    else:
        try:
            backlog = int(client.xlen(constants.task_stream(owner)) or 0)
        except Exception as exc:
            log.warning("queue backlog query failed: %s", exc)

    pel_oldest = 0
    try:
        pending = client.xpending_range(
            constants.result_stream(owner), constants.result_group(owner), "-", "+", 1
        )
        if pending:
            idle_ms = int(pending[0].get("time_since_delivered") or 0)
            if idle_ms > 0:
                pel_oldest = idle_ms // 1000
    except Exception as exc:
        log.debug("pel query skipped: %s", exc)

    heartbeat_missing = 0
    try:
        ids = rt.store.list_judging_ids()
    except Exception as exc:
        log.warning("judging ids query failed: %s", exc)
        ids = []
    if ids:
        try:
            pipe = client.pipeline()
            for submission_id in ids:
                pipe.exists(constants.heartbeat_key(submission_id))
            results = pipe.execute()
            heartbeat_missing = sum(1 for value in results if int(value) == 0)
        except Exception as exc:
            log.warning("heartbeat query failed: %s", exc)

    dlq_count = 0
    try:
        dlq_count = int(client.xlen(constants.dlq_stream(owner)) or 0)
    except Exception as exc:
        log.warning("dlq count query failed: %s", exc)

    return ok(
        dto.health(
            status,
            backlog,
            pel_oldest,
            heartbeat_missing,
            dlq_count,
            format_time(now()),
        )
    )


def dlq(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    deps.require_admin(rt, request)
    cfg = rt.config
    page, page_size = parse_page(
        request.query_params.get("page"),
        request.query_params.get("pageSize"),
        cfg.page_size_default,
        cfg.page_size_max,
    )
    client = rt.queue_client
    owner = rt.config.owner
    stream = constants.dlq_stream(owner)

    total = 0
    items: list[dict[str, Any]] = []
    try:
        total = int(client.xlen(stream) or 0)
        end = page * page_size
        messages = client.xrevrange(stream, "+", "-", count=end) if end > 0 else []
        start = (page - 1) * page_size
        if start < len(messages):
            for message_id, fields in messages[start : start + page_size]:
                items.append(
                    {
                        "message_id": message_id,
                        "owner": owner,
                        "stream": fields.get("source") or "",
                        "reason": fields.get("reason") or "",
                        "failed_at": _format_failed_at(fields.get("failedAt") or ""),
                    }
                )
    except Exception as exc:
        log.warning("dlq query failed: %s", exc)
        raise
    return ok({"items": [dto.dlq_entry(item) for item in items], "total": total})


def _format_failed_at(raw: str) -> str:
    if raw.strip() == "":
        return raw
    parsed = parse_rfc3339(raw)
    if parsed is not None:
        return format_time(parsed)
    return raw
