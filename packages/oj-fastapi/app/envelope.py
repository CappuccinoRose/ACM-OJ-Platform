"""统一信封、traceId、时间格式与严格参数解析。

口径逐项对齐 packages/oj-go/internal/httpx：不依赖 FastAPI 的自动 body 校验，
所有 JSON 请求体手工解析，拒绝未知字段与尾随内容。
"""

import json
import re
import secrets
from datetime import datetime, timedelta
from typing import Any
from zoneinfo import ZoneInfo

from fastapi.responses import JSONResponse

from app import constants

TRACE_HEADER = "X-Trace-Id"
JSON_MEDIA_TYPE = "application/json; charset=utf-8"

TIME_LOCATION = ZoneInfo("Asia/Shanghai")

_TRACE_PATTERN = re.compile(r"^[0-9a-f]{32}$")
_INT_PATTERN = re.compile(r"^[+-]?\d+$")
_RFC3339_PATTERN = re.compile(
    r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?([+-]\d{2}:\d{2}|Z)$"
)
_INT64_MIN = -(2**63)
_INT64_MAX = 2**63 - 1


class ApiError(Exception):
    """业务错误；data 用于 retryAfterMs、missingFields 等补充信息。"""

    def __init__(self, code: int, data: Any = None) -> None:
        super().__init__(str(code))
        self.code = code
        self.data = data


def invalid() -> ApiError:
    return ApiError(constants.CODE_INVALID_PARAM)


# ---------------------------------------------------------------- traceId


def new_trace_id() -> str:
    return secrets.token_hex(16)


def valid_trace_id(value: str) -> bool:
    return bool(_TRACE_PATTERN.match(value or ""))


def resolve_trace_id(header_value: str | None) -> str:
    if header_value and valid_trace_id(header_value):
        return header_value
    return new_trace_id()


# ---------------------------------------------------------------- 时间


def now() -> datetime:
    return datetime.now(TIME_LOCATION)


def to_db(value: datetime) -> datetime:
    """写库用东八区墙钟时间（与 Go DSN loc 行为一致）。"""

    return value.astimezone(TIME_LOCATION).replace(tzinfo=None)


def from_db(value: datetime | None) -> datetime | None:
    """读库后按东八区解释 DATETIME。"""

    if value is None:
        return None
    if value.tzinfo is None:
        return value.replace(tzinfo=TIME_LOCATION)
    return value.astimezone(TIME_LOCATION)


def format_time(value: datetime) -> str:
    """RFC3339 带时区、毫秒精度。"""

    local = value.astimezone(TIME_LOCATION)
    milliseconds = local.microsecond // 1000
    base = local.replace(microsecond=0).strftime("%Y-%m-%dT%H:%M:%S")
    return f"{base}.{milliseconds:03d}{_offset(local)}"


def format_time_ptr(value: datetime | None) -> str | None:
    if value is None:
        return None
    return format_time(value)


def _offset(value: datetime) -> str:
    offset = value.utcoffset()
    if offset is None:
        offset = timedelta(0)
    total = int(offset.total_seconds())
    sign = "+" if total >= 0 else "-"
    total = abs(total)
    return f"{sign}{total // 3600:02d}:{total % 3600 // 60:02d}"


def parse_rfc3339(raw: str) -> datetime | None:
    """严格解析 RFC3339（必须带时区）。"""

    if not _RFC3339_PATTERN.match(raw):
        return None
    try:
        value = datetime.fromisoformat(raw.replace("Z", "+00:00"))
    except ValueError:
        return None
    if value.tzinfo is None:
        return None
    return value.astimezone(TIME_LOCATION)


def parse_parseable_time(raw: str) -> datetime:
    """结果消息时间解析：失败回落到当前时间，对齐 Go parseTime。"""

    for parser in (parse_rfc3339, lambda text: datetime.fromisoformat(text)):
        try:
            value = parser(raw)
        except ValueError:
            continue
        if value is None:
            continue
        return from_db(value) or now()
    return now()


# ---------------------------------------------------------------- 响应信封


def json_response(
    http_status: int,
    code: int,
    message: str,
    data: Any,
    trace_id: str,
    extra_headers: dict[str, str] | None = None,
) -> JSONResponse:
    payload = {"code": code, "message": message, "data": data, "traceId": trace_id}
    headers = {TRACE_HEADER: trace_id}
    if extra_headers:
        headers.update(extra_headers)
    return JSONResponse(
        status_code=http_status,
        content=payload,
        media_type=JSON_MEDIA_TYPE,
        headers=headers,
    )


def ok(data: Any) -> tuple[int, int, str, Any]:
    return 200, constants.CODE_OK, "ok", data


def accepted(data: Any) -> tuple[int, int, str, Any]:
    return 202, constants.CODE_OK, "accepted", data


def null_ok() -> tuple[int, int, str, Any]:
    return 200, constants.CODE_OK, "ok", None


# ---------------------------------------------------------------- 参数解析


def _parse_int(raw: str) -> int | None:
    if not _INT_PATTERN.match(raw):
        return None
    try:
        return int(raw)
    except ValueError:
        return None


def parse_page(
    raw_page: str | None, raw_page_size: str | None, default_size: int, max_size: int
) -> tuple[int, int]:
    """偏移分页：非法或越界键回默认值，不报错。"""

    page = 1
    page_size = default_size
    if raw_page:
        value = _parse_int(raw_page)
        if value is not None and value >= 1:
            page = value
    if raw_page_size:
        value = _parse_int(raw_page_size)
        if value is not None and value >= 1:
            page_size = min(value, max_size)
    return page, page_size


def parse_int64_query(raw: str | None) -> int | None:
    """正整数查询参数；空表示未提供，非法或小于 1 抛 10001。"""

    if raw is None or raw == "":
        return None
    value = _parse_int(raw)
    if value is None or value < 1:
        raise invalid()
    return value


def parse_time_query(raw: str | None) -> datetime | None:
    if raw is None or raw == "":
        return None
    value = parse_rfc3339(raw)
    if value is None:
        raise invalid()
    return value


def parse_path_id(raw: str | None) -> int:
    """path 中的 id：非法或小于 1 抛 10001。"""

    value = _parse_int(raw or "")
    if value is None or value < 1:
        raise invalid()
    return value


class JsonBody:
    """严格 JSON 对象读取：未知字段、类型不符一律 10001。"""

    def __init__(self, raw: dict[str, Any], allowed: tuple[str, ...]) -> None:
        for key in raw:
            if key not in allowed:
                raise invalid()
        self._raw = raw

    @staticmethod
    def parse(body: bytes, allowed: tuple[str, ...]) -> "JsonBody":
        if not body:
            raise invalid()
        try:
            text = body.decode("utf-8")
        except UnicodeDecodeError as exc:
            raise invalid() from exc
        stripped = text.lstrip()
        decoder = json.JSONDecoder()
        try:
            value, index = decoder.raw_decode(stripped)
        except ValueError as exc:
            raise invalid() from exc
        if stripped[index:].strip() != "":
            raise invalid()
        if not isinstance(value, dict):
            raise invalid()
        return JsonBody(value, allowed)

    def has(self, key: str) -> bool:
        return key in self._raw

    def get_str(self, key: str) -> str:
        value = self._raw.get(key)
        if value is None:
            return ""
        if not isinstance(value, str):
            raise invalid()
        return value

    def get_int(self, key: str) -> int:
        value = self._raw.get(key)
        if value is None:
            return 0
        return _check_int(value)

    def get_optional_int(self, key: str) -> tuple[bool, int | None]:
        if key not in self._raw or self._raw[key] is None:
            return False, None
        return True, _check_int(self._raw[key])

    def get_nullable_str(self, key: str) -> tuple[bool, str | None]:
        if key not in self._raw:
            return False, None
        value = self._raw[key]
        if value is None:
            return True, None
        if not isinstance(value, str):
            raise invalid()
        return True, value

    def get_list(self, key: str) -> list[Any]:
        value = self._raw.get(key)
        if value is None:
            return []
        if not isinstance(value, list):
            raise invalid()
        return value


def _check_int(value: Any) -> int:
    if isinstance(value, bool) or not isinstance(value, int):
        raise invalid()
    if value < _INT64_MIN or value > _INT64_MAX:
        raise invalid()
    return value


def rune_length(value: str) -> int:
    return len(value)


def byte_length(value: str) -> int:
    return len(value.encode("utf-8"))
