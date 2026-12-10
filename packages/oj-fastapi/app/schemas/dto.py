"""对外字段集合，逐项对齐 packages/oj-go/internal/dto。"""

from __future__ import annotations

import json
from typing import Any

from app import constants
from app.envelope import format_time, format_time_ptr


def user_profile(user: dict[str, Any]) -> dict[str, Any]:
    return {
        "id": user["id"],
        "username": user["username"],
        "role": constants.user_role_name(user["role"]),
        "status": constants.user_status_name(user["status"]),
        "submitCount": user["submit_count"],
        "solvedCount": user["solved_count"],
        "lastLoginAt": format_time_ptr(user["last_login_at"]),
        "createdAt": format_time(user["created_at"]),
    }


def tag(item: dict[str, Any]) -> dict[str, Any]:
    return {
        "id": item["id"],
        "name": item["name"],
        "createdAt": format_time(item["created_at"]),
    }


def problem_summary(problem: dict[str, Any]) -> dict[str, Any]:
    submit_count = problem["submit_count"]
    rate = 0.0
    if submit_count > 0:
        rate = problem["accepted_count"] / submit_count
    return {
        "id": problem["id"],
        "title": problem["title"],
        "difficulty": constants.difficulty_name(problem["difficulty"]),
        "status": constants.problem_status_name(problem["status"]),
        "tags": [tag(item) for item in problem.get("tags") or []],
        "submitCount": submit_count,
        "acceptedCount": problem["accepted_count"],
        "acceptanceRate": rate,
        "favorited": bool(problem.get("favorited")),
        "updatedAt": format_time(problem["updated_at"]),
    }


def problem_detail(problem: dict[str, Any]) -> dict[str, Any]:
    detail = problem_summary(problem)
    detail.update(
        {
            "description": problem["description"],
            "inputDesc": problem["input_desc"],
            "outputDesc": problem["output_desc"],
            "sampleInput": problem["sample_input"],
            "sampleOutput": problem["sample_output"],
            "hint": problem["hint"],
            "timeLimitMs": problem["time_limit_ms"],
            "memoryLimitMb": problem["memory_limit_mb"],
            "version": problem["version"],
            "createdAt": format_time(problem["created_at"]),
        }
    )
    return detail


def submission_accepted(public_id: str, status: int, created_at: Any) -> dict[str, Any]:
    return {
        "publicId": public_id,
        "status": constants.submission_status_name(status),
        "createdAt": format_time(created_at),
    }


def submission_summary(submission: dict[str, Any]) -> dict[str, Any]:
    summary = {
        "publicId": submission["public_id"],
        "problemId": submission["problem_id"],
        "problemTitle": submission["problem_title"],
        "language": submission["language"],
        "status": constants.submission_status_name(submission["status"]),
    }
    if submission.get("judge_time_ms") is not None:
        summary["judgeTimeMs"] = submission["judge_time_ms"]
    if submission.get("judge_memory_kb") is not None:
        summary["judgeMemoryKb"] = submission["judge_memory_kb"]
    summary["createdAt"] = format_time(submission["created_at"])
    return summary


def submission_detail(submission: dict[str, Any], judge_detail_max: int) -> dict[str, Any]:
    detail = submission_summary(submission)
    detail.update(
        {
            "code": submission["code"],
            "codeLength": submission["code_length"],
            "timeLimitMs": submission["time_limit_ms"],
            "memoryLimitMb": submission["memory_limit_mb"],
            "caseVersion": submission["case_version"],
            "caseCount": submission["case_count"],
        }
    )
    if not constants.is_terminal_submission(submission["status"]):
        return detail

    if submission.get("error_message") is not None:
        detail["errorMessage"] = submission["error_message"]
    started_at = submission.get("judge_started_at")
    if started_at is not None:
        detail["judgeStartedAt"] = format_time(started_at)
    finished_at = submission.get("judge_finished_at")
    if finished_at is not None:
        detail["judgeFinishedAt"] = format_time(finished_at)

    raw = submission.get("detail_json")
    if raw:
        try:
            parsed = json.loads(raw)
        except ValueError:
            parsed = None
        if isinstance(parsed, list):
            details = [case_result(item) for item in parsed if isinstance(item, dict)]
            truncated = False
            if judge_detail_max > 0 and len(details) > judge_detail_max:
                details = details[:judge_detail_max]
                truncated = True
            if (
                submission["status"] != constants.STATUS_COMPILE_ERROR
                and submission["case_count"] > len(details)
            ):
                truncated = True
            if details:
                detail["details"] = details
            if truncated:
                detail["detailsTruncated"] = True
    return detail


def case_result(item: dict[str, Any]) -> dict[str, Any]:
    return {
        "caseNo": item.get("caseNo", 0),
        "status": item.get("status", ""),
        "timeMs": item.get("timeMs", 0),
        "memoryKb": item.get("memoryKb", 0),
    }


def test_case_meta(updated: dict[str, Any]) -> dict[str, Any]:
    return {
        "caseVersion": updated["case_version"],
        "caseCount": updated["case_count"],
        "caseBytes": updated["case_bytes"],
        "updatedAt": format_time_ptr(updated["case_updated_at"]),
    }


def ticket(value: str, expires_in: int) -> dict[str, Any]:
    return {"ticket": value, "expiresIn": expires_in}


def health(
    status: str,
    queue_backlog: int,
    pel_oldest_seconds: int,
    heartbeat_missing: int,
    dlq_count: int,
    checked_at: str,
) -> dict[str, Any]:
    return {
        "status": status,
        "queueBacklog": queue_backlog,
        "pelOldestSeconds": pel_oldest_seconds,
        "heartbeatMissing": heartbeat_missing,
        "dlqCount": dlq_count,
        "checkedAt": checked_at,
    }


def dlq_entry(item: dict[str, Any]) -> dict[str, Any]:
    return {
        "messageId": item["message_id"],
        "owner": item["owner"],
        "stream": item["stream"],
        "reason": item["reason"],
        "failedAt": item["failed_at"],
    }
