#!/usr/bin/env python3
"""OpenAPI 3.1 契约与共享常量一致性检查。

M0/M1 CI 卡点：
- OpenAPI 版本必须为 3.1.x；
- 接口必须正好 34 个，x-oj-api-id 必须为 API-01..API-34 且唯一；
- operationId 唯一，每个操作有 tags / responses / 成功响应；
- 禁止 OpenAPI 2/3.0 风格的 nullable；
- 所有本地 $ref 必须可解析；
- 对外枚举必须与 packages/oj-common/constants/constants.yaml 完全一致；
- 错误码集合必须与 design.md §5.4 完全一致。
"""

from __future__ import annotations

import argparse
import sys
from pathlib import Path
from typing import Any

try:
    import yaml
except ImportError:  # pragma: no cover
    print("缺少依赖 PyYAML，请先执行: python -m pip install -r scripts/requirements.txt", file=sys.stderr)
    sys.exit(2)

REPO_ROOT = Path(__file__).resolve().parents[1]
DEFAULT_SPEC = REPO_ROOT / "packages" / "oj-common" / "proto" / "openapi.yaml"
DEFAULT_CONSTANTS = REPO_ROOT / "packages" / "oj-common" / "constants" / "constants.yaml"

HTTP_METHODS = {"get", "put", "post", "delete", "patch", "head", "options", "trace"}
EXPECTED_API_IDS = {f"API-{i:02d}" for i in range(1, 35)}
EXPECTED_ERROR_CODES = {
    0,
    10001, 10002, 10003, 10004, 10005, 10006,
    20001, 20002, 20003, 20004, 20005,
    30001, 30002, 30003, 30004, 30005,
    40001,
    90001,
}
ENUM_MAPPING = {
    "SubmissionStatus": "submissionStatus",
    "ProblemStatus": "problemStatus",
    "Difficulty": "difficulty",
    "UserRole": "userRole",
    "UserStatus": "userStatus",
    "Language": "language",
}


class Checker:
    def __init__(self) -> None:
        self.errors: list[str] = []
        self.warnings: list[str] = []

    def error(self, message: str) -> None:
        self.errors.append(message)

    def warn(self, message: str) -> None:
        self.warnings.append(message)


def walk(node: Any):
    if isinstance(node, dict):
        yield node
        for value in node.values():
            yield from walk(value)
    elif isinstance(node, list):
        for item in node:
            yield from walk(item)


def resolve_ref(document: dict[str, Any], ref: str) -> Any:
    if not ref.startswith("#/"):
        raise KeyError(f"不支持外部引用: {ref}")
    current: Any = document
    for raw in ref[2:].split("/"):
        token = raw.replace("~1", "/").replace("~0", "~")
        if isinstance(current, list):
            current = current[int(token)]
        elif isinstance(current, dict) and token in current:
            current = current[token]
        else:
            raise KeyError(ref)
    return current


def check_api_ids(checker: Checker, document: dict[str, Any]) -> None:
    found: dict[str, str] = {}
    operations: list[tuple[str, str, dict[str, Any]]] = []

    for path, path_item in (document.get("paths") or {}).items():
        for method, operation in path_item.items():
            if method not in HTTP_METHODS:
                continue
            operations.append((path, method, operation))
            api_id = operation.get("x-oj-api-id")
            if not api_id:
                checker.error(f"{method.upper()} {path} 缺少 x-oj-api-id")
                continue
            if api_id in found:
                checker.error(f"x-oj-api-id 重复: {api_id} 同时出现在 {found[api_id]} 与 {method.upper()} {path}")
            found[api_id] = f"{method.upper()} {path}"

            if not operation.get("operationId"):
                checker.error(f"{api_id} 缺少 operationId")
            if not operation.get("tags"):
                checker.error(f"{api_id} 缺少 tags")
            responses = operation.get("responses") or {}
            if not responses:
                checker.error(f"{api_id} 缺少 responses")
            if "204" in responses:
                checker.error(f"{api_id} 使用了 204；design.md 要求删除统一 200 + data:null")
            success = {"200", "201", "202", "101"} & set(responses)
            if not success:
                checker.error(f"{api_id} 缺少成功响应（200/202/101）")
            if operation.get("x-required-role") == "ADMIN" and not path.startswith("/admin/"):
                checker.error(f"{api_id} 标记管理员但路径不在 /admin/ 下")

    missing = EXPECTED_API_IDS - set(found)
    extra = set(found) - EXPECTED_API_IDS
    if missing:
        checker.error(f"缺少接口编号: {', '.join(sorted(missing))}")
    if extra:
        checker.error(f"多余接口编号: {', '.join(sorted(extra))}")
    if len(operations) != 34:
        checker.error(f"接口总数应为 34，实际 {len(operations)}")

    operation_ids: dict[str, str] = {}
    for path, method, operation in operations:
        op_id = operation.get("operationId")
        if not op_id:
            continue
        if op_id in operation_ids:
            checker.error(f"operationId 重复: {op_id}（{operation_ids[op_id]} 与 {method.upper()} {path}）")
        operation_ids[op_id] = f"{method.upper()} {path}"

    print(f"[api] 发现 {len(operations)} 个操作，{len(found)} 个唯一 API 编号")


def check_refs(checker: Checker, document: dict[str, Any]) -> None:
    count = 0
    for node in walk(document):
        ref = node.get("$ref") if isinstance(node, dict) else None
        if not isinstance(ref, str):
            continue
        count += 1
        try:
            resolve_ref(document, ref)
        except (KeyError, ValueError, IndexError):
            checker.error(f"无法解析的 $ref: {ref}")
    print(f"[ref] 校验 {count} 个本地引用")


def check_no_nullable(checker: Checker, document: dict[str, Any]) -> None:
    for node in walk(document):
        if "nullable" in node:
            checker.error("检测到 OpenAPI 3.0 风格 nullable；3.1 请使用 type 数组或 null 类型")


def check_envelope(checker: Checker, document: dict[str, Any]) -> None:
    schemas = (document.get("components") or {}).get("schemas") or {}
    envelope = schemas.get("BaseEnvelope")
    if not envelope:
        checker.error("缺少 components.schemas.BaseEnvelope")
        return
    required = set(envelope.get("required") or [])
    expected = {"code", "message", "data", "traceId"}
    if required != expected:
        checker.error(f"BaseEnvelope required 应为 {sorted(expected)}，实际 {sorted(required)}")


def check_enums(checker: Checker, document: dict[str, Any], constants: dict[str, Any]) -> None:
    schemas = (document.get("components") or {}).get("schemas") or {}
    enums = constants.get("enums") or {}
    for schema_name, constant_key in ENUM_MAPPING.items():
        schema = schemas.get(schema_name) or {}
        spec_values = schema.get("enum")
        constant_values = enums.get(constant_key)
        if not spec_values:
            checker.error(f"OpenAPI 枚举 {schema_name} 缺失或没有 enum")
            continue
        if not constant_values:
            checker.error(f"constants.yaml 缺少 enums.{constant_key}")
            continue
        if list(spec_values) != list(constant_values):
            checker.error(
                f"枚举不一致 {schema_name} vs enums.{constant_key}: "
                f"{spec_values} != {constant_values}"
            )
    print("[enum] 对外枚举与 constants.yaml 对齐检查完成")


def check_constants(checker: Checker, constants: dict[str, Any], document: dict[str, Any]) -> None:
    error_codes = constants.get("errorCodes") or {}
    actual_codes = set()
    for key, value in error_codes.items():
        try:
            code = int(key)
        except (TypeError, ValueError):
            checker.error(f"错误码键不是整数: {key!r}")
            continue
        actual_codes.add(code)
        if not isinstance(value, dict):
            checker.error(f"错误码 {code} 定义不是对象")
            continue
        http = value.get("http")
        if not isinstance(http, list) or not http:
            checker.error(f"错误码 {code} 缺少 http 列表")
        if not value.get("zh"):
            checker.error(f"错误码 {code} 缺少中文文案")

    missing = EXPECTED_ERROR_CODES - actual_codes
    extra = actual_codes - EXPECTED_ERROR_CODES
    if missing:
        checker.error(f"缺少错误码: {sorted(missing)}")
    if extra:
        checker.error(f"多余错误码: {sorted(extra)}")

    limits = constants.get("limits") or {}
    expected_limit_keys = {
        "codeMaxBytes", "testCaseMaxCount", "testCaseItemMaxBytes", "testCaseTotalMaxBytes",
        "compileOutputMaxBytes", "runOutputMaxBytes", "judgeTotalTimeoutMs",
        "heartbeatIntervalSeconds", "heartbeatTtlSeconds", "wsTicketTtlSeconds",
        "submitRatePerUserPerSecond", "pageSizeDefault", "pageSizeMax", "hotRetentionDays",
        "judgeDetailMaxItems", "errorMessageMaxChars", "maxBackendRedelivery",
    }
    missing_limits = expected_limit_keys - set(limits)
    if missing_limits:
        checker.error(f"limits 缺少键: {sorted(missing_limits)}")

    if limits.get("pageSizeMax") != 100:
        checker.error("limits.pageSizeMax 必须为 100")
    if limits.get("testCaseMaxCount") != 100:
        checker.error("limits.testCaseMaxCount 必须为 100")
    if limits.get("judgeTotalTimeoutMs") != 60000:
        checker.error("limits.judgeTotalTimeoutMs 必须为 60000")

    schemas = (document.get("components") or {}).get("schemas") or {}
    page_schema = (schemas.get("PageMeta") or {}).get("properties") or {}
    page_size = (page_schema.get("pageSize") or {})
    if page_size.get("maximum") != limits.get("pageSizeMax"):
        checker.error("OpenAPI PageMeta.pageSize.maximum 与 constants.limits.pageSizeMax 不一致")

    print(f"[constants] 错误码 {len(actual_codes)} 个，limits {len(limits)} 项")


def main() -> int:
    parser = argparse.ArgumentParser(description="校验 ACM-OJ OpenAPI 契约与共享常量")
    parser.add_argument("--spec", type=Path, default=DEFAULT_SPEC)
    parser.add_argument("--constants", type=Path, default=DEFAULT_CONSTANTS)
    args = parser.parse_args()

    checker = Checker()
    if not args.spec.exists():
        print(f"契约文件不存在: {args.spec}", file=sys.stderr)
        return 2
    if not args.constants.exists():
        print(f"常量文件不存在: {args.constants}", file=sys.stderr)
        return 2

    with args.spec.open("r", encoding="utf-8") as handle:
        document = yaml.safe_load(handle)
    with args.constants.open("r", encoding="utf-8") as handle:
        constants = yaml.safe_load(handle)

    if not isinstance(document, dict):
        print("契约根节点必须是对象", file=sys.stderr)
        return 2
    version = str(document.get("openapi", ""))
    if not version.startswith("3.1."):
        checker.error(f"openapi 版本必须为 3.1.x，实际 {version!r}")

    check_api_ids(checker, document)
    check_refs(checker, document)
    check_no_nullable(checker, document)
    check_envelope(checker, document)
    check_enums(checker, document, constants or {})
    check_constants(checker, constants or {}, document)

    if checker.warnings:
        for warning in checker.warnings:
            print(f"[warn] {warning}")
    if checker.errors:
        print("\n契约检查失败：", file=sys.stderr)
        for error in checker.errors:
            print(f"  - {error}", file=sys.stderr)
        return 1

    print("契约检查通过：OpenAPI 3.1、34 个接口、枚举/错误码/常量一致。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
