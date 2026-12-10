"""任务投递：对齐 packages/oj-go/internal/queue，消息字段与字段顺序一致。"""

from __future__ import annotations

import json
from typing import Any

from app import constants


def go_json_dumps(value: Any) -> str:
    """复刻 Go encoding/json 的 HTML 转义与紧凑分隔符。"""

    text = json.dumps(value, ensure_ascii=False, separators=(",", ":"))
    return (
        text.replace("<", "\\u003c")
        .replace(">", "\\u003e")
        .replace("&", "\\u0026")
        .replace("\u2028", "\\u2028")
        .replace("\u2029", "\\u2029")
    )


def task_message(
    *,
    submission_id: int,
    public_id: str,
    problem_id: int,
    user_id: int,
    owner: str,
    language: str,
    code: str,
    time_limit_ms: int,
    memory_limit_mb: int,
    case_version: int,
    case_count: int,
    trace_id: str,
    enqueued_at: str,
) -> dict[str, Any]:
    """字段顺序与 Go queue.TaskMessage 完全一致。"""

    return {
        "schemaVersion": 1,
        "submissionId": submission_id,
        "publicId": public_id,
        "problemId": problem_id,
        "userId": user_id,
        "owner": owner,
        "language": language,
        "code": code,
        "timeLimitMs": time_limit_ms,
        "memoryLimitMb": memory_limit_mb,
        "caseVersion": case_version,
        "caseCount": case_count,
        "traceId": trace_id,
        "enqueuedAt": enqueued_at,
    }


class Publisher:
    """追加任务流并登记 judge:queued:<owner> 集合。"""

    def __init__(self, client: Any, owner: str) -> None:
        self.client = client
        self.owner = owner

    def publish(self, message: dict[str, Any]) -> None:
        payload = go_json_dumps(message)
        owner = message.get("owner") or self.owner
        pipe = self.client.pipeline(transaction=True)
        pipe.xadd(constants.task_stream(owner), {"payload": payload})
        pipe.sadd(constants.queued_set(owner), message["submissionId"])
        pipe.execute()
