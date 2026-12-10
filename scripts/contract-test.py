#!/usr/bin/env python3
"""ACM-OJ 三栈契约测试（M4）。

对 Go / SpringBoot / FastAPI 三套后端依次：
  1. 清空业务库与判题库、清空 Redis 四个逻辑库；
  2. 写入同一份确定性种子数据（固定自增 ID、固定时间）；
  3. 启动后端，按同一脚本发送正常、业务失败、边界三类请求；
  4. 归一化动态值（traceId、令牌、新生成的 ULID、游标、时间、重试毫秒）；
  5. 停机并保存归一化响应记录；
最后逐项严格比对三套记录：HTTP 状态、业务码、字段集合、类型、排序、分页、空值、时间格式、错误文案。
字段集合严格比对，多一个字段也算不一致。

用法：
  python scripts/contract-test.py                 # 构建并依次跑三套后比对
  python scripts/contract-test.py --only go       # 只跑一套并保留记录
  python scripts/contract-test.py --no-build      # 跳过 Go/Maven 构建
  python scripts/contract-test.py --compare-only   # 只比对已有记录

环境变量：
  CONTRACT_DB_HOST/PORT/USER/PASSWORD  默认 127.0.0.1/3307/root/dev_root_password
  CONTRACT_REDIS_HOST/PORT             默认 127.0.0.1/6379
  CONTRACT_JWT_SECRET                  默认 dev-only-change-me
"""

from __future__ import annotations

import argparse
import base64
import json
import os
import re
import shutil
import signal
import subprocess
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone, timedelta
from pathlib import Path
from typing import Any

try:
    import bcrypt
    import pymysql
    import redis
except ImportError as exc:  # pragma: no cover
    print(f"缺少依赖: {exc}。请先 pip install pymysql redis bcrypt", file=sys.stderr)
    sys.exit(2)

ROOT = Path(__file__).resolve().parent.parent
TMP = ROOT / ".tmp" / "contract"
TMP.mkdir(parents=True, exist_ok=True)

DB_HOST = os.environ.get("CONTRACT_DB_HOST", "127.0.0.1")
DB_PORT = int(os.environ.get("CONTRACT_DB_PORT", "3307"))
DB_USER = os.environ.get("CONTRACT_DB_USER", "root")
DB_PASSWORD = os.environ.get("CONTRACT_DB_PASSWORD", "dev_root_password")
REDIS_HOST = os.environ.get("CONTRACT_REDIS_HOST", "127.0.0.1")
REDIS_PORT = int(os.environ.get("CONTRACT_REDIS_PORT", "6379"))
JWT_SECRET = os.environ.get("CONTRACT_JWT_SECRET", "dev-only-change-me")

TRACE = "0123456789abcdef0123456789abcdef"
GATEWAY_PORT = 18080
TZ = timezone(timedelta(hours=8))
RFC3339_MS = re.compile(r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}[+-]\d{2}:\d{2}$")
ULID_RE = re.compile(r"^[0-9A-HJKMNP-TV-Z]{26}$")
MSG_ID_RE = re.compile(r"^\d{10,}-\d+$")
JWT_RE = re.compile(r"^eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$")
FORBIDDEN_KEYS = {"input", "output", "inputData", "outputData", "input_data", "output_data", "type"}

SEEDED_PUBLIC_IDS = {
    "01J8ZQ7K3M4N5P6Q7R8S9T0V1W",
    "01J8ZQ7K3M4N5P6Q7R8S9T0V1X",
    "01J8ZQ7K3M4N5P6Q7R8S9T0V1Y",
    "01J8ZQ7K3M4N5P6Q7R8S9T0V1Z",
}

FIXED_TIMES = {
    "2026-10-01T10:00:00.000+08:00",
    "2026-11-01T09:00:00.000+08:00",
    "2026-11-01T10:00:00.000+08:00",
    "2026-11-02T10:00:00.000+08:00",
    "2026-11-03T10:00:00.000+08:00",
    "2026-11-04T10:00:00.000+08:00",
    "2026-11-05T10:00:00.000+08:00",
    "2026-11-20T10:00:00.000+08:00",
    "2026-12-01T09:30:00.000+08:00",
    "2026-12-01T10:00:00.000+08:00",
    "2026-12-01T10:05:00.000+08:00",
    "2026-12-01T10:05:01.000+08:00",
    "2026-12-01T10:05:03.000+08:00",
    "2026-12-01T10:06:00.000+08:00",
    "2026-12-01T10:07:00.000+08:00",
    "2026-12-01T10:10:00.000+08:00",
    "2026-12-02T10:00:00.000+08:00",
    "2026-12-05T10:00:00.000+08:00",
}


def out(message: str) -> None:
    print(message, flush=True)


def db_connect():
    return pymysql.connect(
        host=DB_HOST, port=DB_PORT, user=DB_USER, password=DB_PASSWORD,
        charset="utf8mb4", autocommit=True, connect_timeout=10,
        cursorclass=pymysql.cursors.DictCursor,
    )


def reset_and_seed(name: str) -> None:
    conn = db_connect()
    try:
        with conn.cursor() as cur:
            for table in ("problem_tag", "problem_favorite", "submit_record_archive",
                          "submit_record", "tag", "problem", "user"):
                cur.execute(f"TRUNCATE TABLE `oj`.`{table}`")
            cur.execute("TRUNCATE TABLE `oj_judge`.`test_case`")
            hashes = {
                "admin": bcrypt.hashpw(b"AdminPass123", bcrypt.gensalt(rounds=12)).decode(),
                "alice": bcrypt.hashpw(b"AlicePass123", bcrypt.gensalt(rounds=12)).decode(),
                "bob": bcrypt.hashpw(b"BobPass123", bcrypt.gensalt(rounds=12)).decode(),
                "disabled": bcrypt.hashpw(b"Disabled123", bcrypt.gensalt(rounds=12)).decode(),
            }
            cur.executemany(
                "INSERT INTO `oj`.`user` (id, username, password_hash, role, status, token_version,"
                " submit_count, solved_count, last_login_at, created_at, updated_at)"
                " VALUES (%s,%s,%s,%s,%s,1,%s,%s,NULL,%s,%s)",
                [
                    (1, "admin", hashes["admin"], 1, 1, 0, 0, "2026-11-01 09:00:00.000", "2026-11-01 09:00:00.000"),
                    (2, "alice", hashes["alice"], 0, 1, 2, 1, "2026-11-01 09:00:00.000", "2026-11-01 09:00:00.000"),
                    (3, "bob", hashes["bob"], 0, 1, 1, 0, "2026-11-01 09:00:00.000", "2026-11-01 09:00:00.000"),
                    (4, "disabled", hashes["disabled"], 0, 2, 0, 0, "2026-11-01 09:00:00.000", "2026-11-01 09:00:00.000"),
                ],
            )
            cur.executemany(
                "INSERT INTO `oj`.`tag` (id, name, created_at) VALUES (%s,%s,%s)",
                [(1, "dp", "2026-11-01 09:00:00.000"), (2, "graph", "2026-11-01 09:00:00.000")],
            )
            cur.execute(
                "INSERT INTO `oj`.`problem` (id, title, difficulty, description, input_desc, output_desc,"
                " sample_input, sample_output, hint, time_limit_ms, memory_limit_mb, case_version, case_count,"
                " case_bytes, case_updated_at, status, version, submit_count, accepted_count, is_deleted,"
                " created_by, created_at, updated_at) VALUES"
                " (1001,'Two Sum',1,'# Two Sum','两个整数','和','1 2\\n','3\\n','直接相加',1000,256,3,2,12,"
                "  '2026-12-01 09:30:00.000',1,5,2,1,0,1,'2026-11-01 10:00:00.000','2026-12-01 10:00:00.000'),"
                " (1002,'Draft Problem',2,'draft',NULL,NULL,NULL,NULL,NULL,1000,256,0,0,0,NULL,0,1,0,0,0,1,"
                "  '2026-11-02 10:00:00.000','2026-11-02 10:00:00.000'),"
                " (1003,'Unpublished Problem',3,'hidden','x','y','1\\n','1\\n',NULL,2000,512,2,1,4,"
                "  '2026-11-20 10:00:00.000',2,3,0,0,0,1,'2026-11-03 10:00:00.000','2026-11-03 10:00:00.000'),"
                " (1004,'Deleted Problem',1,'gone',NULL,NULL,NULL,NULL,NULL,1000,256,0,0,0,NULL,1,2,0,0,1,1,"
                "  '2026-11-04 10:00:00.000','2026-11-04 10:00:00.000'),"
                " (1005,'Published Without Cases',2,'no cases','a','b','1','2',NULL,1000,256,0,0,0,NULL,1,1,0,0,0,1,"
                "  '2026-11-05 10:00:00.000','2026-12-02 10:00:00.000')"
            )
            cur.executemany(
                "INSERT INTO `oj`.`problem_tag` (problem_id, tag_id, created_at) VALUES (%s,%s,%s)",
                [(1001, 1, "2026-11-01 10:00:00.000"), (1001, 2, "2026-11-01 10:00:00.000"),
                 (1003, 2, "2026-11-03 10:00:00.000")],
            )
            cur.executemany(
                "INSERT INTO `oj_judge`.`test_case` (problem_id, case_version, case_no, input_data, output_data)"
                " VALUES (%s,%s,%s,%s,%s)",
                [(1001, 3, 1, "1 2\n", "3\n"), (1001, 3, 2, "2 3\n", "5\n"), (1003, 2, 1, "1\n", "1\n")],
            )
            accepted_details = json.dumps([
                {"caseNo": 1, "status": "ACCEPTED", "timeMs": 12, "memoryKb": 16200},
                {"caseNo": 2, "status": "ACCEPTED", "timeMs": 42, "memoryKb": 18320},
            ], separators=(",", ":"))
            wrong_details = json.dumps([
                {"caseNo": 1, "status": "WRONG_ANSWER", "timeMs": 15, "memoryKb": 1000},
            ], separators=(",", ":"))
            cur.executemany(
                "INSERT INTO `oj`.`submit_record` (id, public_id, user_id, problem_id, problem_title, language,"
                " code, code_length, status, time_limit_ms, memory_limit_mb, case_version, case_count,"
                " judge_time_ms, judge_memory_kb, error_message, detail_json, idempotency_key,"
                " judge_started_at, judge_finished_at, created_at) VALUES"
                " (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s)",
                [
                    (100, "01J8ZQ7K3M4N5P6Q7R8S9T0V1W", 2, 1001, "Two Sum", "cpp",
                     "int main(){}", 12, 2, 1000, 256, 3, 2, 42, 18320, None, accepted_details,
                     "seed-key-1", "2026-12-01 10:05:01.000", "2026-12-01 10:05:03.000", "2026-12-01 10:05:00.000"),
                    (101, "01J8ZQ7K3M4N5P6Q7R8S9T0V1X", 2, 1001, "Two Sum", "python",
                     "print(1)", 8, 0, 1000, 256, 3, 2, None, None, None, None,
                     "seed-key-2", None, None, "2026-12-01 10:06:00.000"),
                    (102, "01J8ZQ7K3M4N5P6Q7R8S9T0V1Y", 3, 1001, "Two Sum", "c",
                     "bad", 3, 3, 1000, 256, 3, 2, 15, 1000, "case 1: output mismatch", wrong_details,
                     "seed-key-3", "2026-12-01 10:07:01.000", "2026-12-01 10:07:02.000", "2026-12-01 10:07:00.000"),
                ],
            )
            cur.execute(
                "INSERT INTO `oj`.`submit_record_archive` (id, public_id, user_id, problem_id, problem_title,"
                " language, code, code_length, status, time_limit_ms, memory_limit_mb, case_version, case_count,"
                " judge_time_ms, judge_memory_kb, error_message, detail_json, idempotency_key,"
                " judge_started_at, judge_finished_at, created_at)"
                " VALUES (90,%s,2,1001,'Two Sum','go','old',3,2,1000,256,3,2,10,900,NULL,%s,"
                " 'seed-arch-1','2026-10-01 10:00:01.000','2026-10-01 10:00:02.000','2026-10-01 10:00:00.000')",
                ("01J8ZQ7K3M4N5P6Q7R8S9T0V1Z", wrong_details),
            )
            cur.execute(
                "INSERT INTO `oj`.`problem_favorite` (user_id, problem_id, created_at)"
                " VALUES (2,1001,'2026-12-01 10:10:00.000')"
            )
    finally:
        conn.close()

    clients = [redis.Redis(host=REDIS_HOST, port=REDIS_PORT, db=db) for db in range(4)]
    for client in clients:
        client.flushdb()
    # 种一条死信，覆盖 API-32 非空分支；owner 由各栈归一化。
    clients[1].xadd(
        f"judge:results:dlq:{name}",
        {"payload": "{}", "reason": "contract seed", "failedAt": "2026-12-05T10:00:00.000+08:00",
         "source": f"judge:results:{name}", "schemaVer": 1},
    )
    for client in clients:
        client.close()
    out(f"[seed] {name}: 业务库/判题库已重置并写入固定种子，Redis 0-3 已清空")


class Backend:
    def __init__(self, name: str, port: int):
        self.name = name
        self.port = port
        self.direct = f"http://127.0.0.1:{port}"
        # 契约请求统一经网关，通过 X-OJ-Backend 分流（design.md §9.1）。
        self.base = f"http://127.0.0.1:{GATEWAY_PORT}/api/v1"
        self.proc: subprocess.Popen | None = None
        self.log_path = TMP / f"{name}.log"

    def start(self) -> None:
        env = os.environ.copy()
        env.update({
            "PORT": str(self.port),
            "DB_HOST": DB_HOST, "DB_PORT": str(DB_PORT), "DB_NAME": "oj",
            "DB_USER": "oj_app", "DB_PASSWORD": "dev_app_password",
            "REDIS_ADDR": f"{REDIS_HOST}:{REDIS_PORT}", "REDIS_PASSWORD": "",
            "JWT_SECRET": JWT_SECRET, "BACKEND_TARGET": self.name,
            "SNOWFLAKE_WORKER_ID": {"go": "1", "spring": "2", "fastapi": "3"}[self.name],
            "TZ": "Asia/Shanghai", "GIN_MODE": "release",
        })
        if self.name == "go":
            cmd = [str(TMP / "oj-server.exe")]
            cwd = ROOT / "packages" / "oj-go"
        elif self.name == "spring":
            java_home = os.environ.get("JAVA_HOME", "")
            java_bin = Path(java_home) / "bin" / ("java.exe" if os.name == "nt" else "java")
            cmd = [str(java_bin) if java_home and java_bin.exists() else "java",
                   "-jar", str(ROOT / "packages" / "oj-spring" / "target" / "oj-spring-0.1.0.jar")]
            cwd = ROOT / "packages" / "oj-spring"
        else:
            cmd = [sys.executable, "-m", "uvicorn", "app.main:app", "--host", "127.0.0.1", "--port", str(self.port)]
            cwd = ROOT / "packages" / "oj-fastapi"
            env["PYTHONPATH"] = str(cwd)
        log = open(self.log_path, "w", encoding="utf-8", errors="replace")
        self.proc = subprocess.Popen(cmd, cwd=str(cwd), env=env, stdout=log, stderr=subprocess.STDOUT)
        deadline = time.time() + 120
        while time.time() < deadline:
            if self.proc.poll() is not None:
                log.close()
                tail = self.log_path.read_text(encoding="utf-8", errors="replace")[-3000:]
                raise RuntimeError(f"{self.name} 启动失败，退出码 {self.proc.returncode}\n{tail}")
            try:
                with urllib.request.urlopen(f"{self.direct}/healthz", timeout=2) as resp:
                    if resp.status == 200:
                        out(f"[start] {self.name} 就绪 :{self.port}")
                        return
            except Exception:
                pass
            time.sleep(0.5)
        raise RuntimeError(f"{self.name} 启动超时，日志见 {self.log_path}")

    def stop(self) -> None:
        if self.proc is None:
            return
        try:
            if os.name == "nt":
                subprocess.run(["taskkill", "/F", "/T", "/PID", str(self.proc.pid)],
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
            else:
                self.proc.send_signal(signal.SIGTERM)
                try:
                    self.proc.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    self.proc.kill()
        finally:
            self.proc = None
            time.sleep(0.8)


class Runner:
    def __init__(self, backend: Backend):
        self.backend = backend
        self.records: list[dict[str, Any]] = []
        self.tokens: dict[str, str] = {}
        self.ticket = ""
        self.public_ids: dict[str, str] = {}      # placeholder -> raw
        self.ulid_map: dict[str, str] = {}        # raw -> placeholder
        self.cursor_raw = ""
        self.trace_generated = False

    # ---------- HTTP ----------
    def request(self, name: str, method: str, path: str, body: Any = None,
                token: str | None = None, trace: str = TRACE,
                expect_status: int = 200, expect_code: int = 0,
                check=None, headers: dict[str, str] | None = None) -> dict[str, Any]:
        url = self.backend.base + path
        data = None
        if body is not None:
            data = json.dumps(body, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
        req = urllib.request.Request(url, data=data, method=method)
        req.add_header("Content-Type", "application/json")
        req.add_header("X-Trace-Id", trace)
        req.add_header("X-OJ-Backend", self.backend.name)
        if token:
            req.add_header("Authorization", "Bearer " + token)
        for key, value in (headers or {}).items():
            req.add_header(key, value)
        try:
            with urllib.request.urlopen(req, timeout=30) as resp:
                status = resp.status
                raw = resp.read().decode("utf-8")
                resp_headers = resp.headers
        except urllib.error.HTTPError as exc:
            status = exc.code
            raw = exc.read().decode("utf-8")
            resp_headers = exc.headers
        try:
            parsed = json.loads(raw)
        except json.JSONDecodeError:
            raise AssertionError(f"{name}: 响应不是 JSON: {raw[:300]}")
        if status != expect_status or parsed.get("code") != expect_code:
            raise AssertionError(
                f"{name}: 期望 {expect_status}/{expect_code}，实际 {status}/{parsed.get('code')}，响应 {raw[:500]}"
            )
        trace_id = parsed.get("traceId", "")
        if trace == TRACE:
            if trace_id != TRACE:
                raise AssertionError(f"{name}: traceId 未原样回传: {trace_id}")
            self.trace_generated = False
        else:
            if not re.fullmatch(r"[0-9a-f]{32}", trace_id):
                raise AssertionError(f"{name}: 非法 traceId 未被替换: {trace_id}")
            self.trace_generated = True
        if resp_headers.get("X-Trace-Id") != trace_id:
            raise AssertionError(f"{name}: 响应头 traceId 与响应体不一致")
        assert_no_forbidden(parsed, name)
        if check:
            check(parsed)
        normalized_path = self.normalize_text(path)
        record = {
            "name": name,
            "request": {
                "method": method,
                "path": normalized_path,
                "body": self.normalize(body),
                "auth": "<token>" if token else None,
            },
            "status": status,
            "headers": {
                "cache-control": (resp_headers.get("Cache-Control") or "").lower() or None,
                "content-type": (resp_headers.get("Content-Type") or "").split(";")[0].strip() or None,
                "x-trace-id": "<generated>" if self.trace_generated else "<trace>",
            },
            "body": self.normalize(parsed),
        }
        self.records.append(record)
        return parsed

    # ---------- normalization ----------
    def normalize(self, value: Any, key: str | None = None) -> Any:
        if isinstance(value, dict):
            result = {}
            for item_key, item_value in value.items():
                result[item_key] = self.normalize(item_value, item_key)
            return result
        if isinstance(value, list):
            return [self.normalize(item) for item in value]
        if isinstance(value, bool) or value is None:
            return value
        if isinstance(value, (int, float)):
            if key == "retryAfterMs":
                if not (0 <= value <= 1000):
                    raise AssertionError(f"retryAfterMs 越界: {value}")
                return "<retry>"
            return value
        if isinstance(value, str):
            return self.normalize_text(value, key)
        return value

    def normalize_text(self, text: str, key: str | None = None) -> str:
        if key in {"cursor", "nextCursor"}:
            return "<cursor>"
        if key == "traceId":
            return "<trace>" if not self.trace_generated else "<generated>"
        if key == "owner" and text in {"go", "spring", "fastapi"}:
            return "<owner>"
        if key == "stream" and text.startswith(("judge:results:", "judge:tasks:", "judge:results:dlq:")):
            return re.sub(r"(go|spring|fastapi)$", "<owner>", text)
        if text in self.tokens.values() or JWT_RE.match(text):
            return "<token>"
        if self.ticket and text == self.ticket:
            return "<ticket>"
        if text in SEEDED_PUBLIC_IDS:
            return text
        if text in self.ulid_map:
            return self.ulid_map[text]
        if ULID_RE.fullmatch(text):
            placeholder = f"<ULID:{len(self.ulid_map) + 1}>"
            self.ulid_map[text] = placeholder
            return placeholder
        if self.cursor_raw and text == self.cursor_raw:
            return "<cursor>"
        if "cursor=" in text:
            return re.sub(r"([?&]cursor=)[^&]*", r"\1<cursor>", text)
        if MSG_ID_RE.fullmatch(text):
            return "<messageId>"
        if RFC3339_MS.fullmatch(text):
            return text if text in FIXED_TIMES else "<time>"
        if re.fullmatch(r"[0-9a-f]{48}", text):
            return "<ticket>"
        if len(text) > 1000:
            return f"<long:{len(text)}>"
        # 路径中嵌入的 ULID（如 /submissions/<ulid>）也要按首次出现顺序映射。
        def ulid_repl(match: re.Match) -> str:
            raw = match.group(0)
            if raw in SEEDED_PUBLIC_IDS:
                return raw
            if raw not in self.ulid_map:
                self.ulid_map[raw] = f"<ULID:{len(self.ulid_map) + 1}>"
            return self.ulid_map[raw]

        return re.sub(r"(?<![0-9A-Z])[0-9A-HJKMNP-TV-Z]{26}(?![0-9A-Z])", ulid_repl, text)


def assert_no_forbidden(payload: Any, name: str) -> None:
    if isinstance(payload, dict):
        for key, value in payload.items():
            if key in FORBIDDEN_KEYS:
                raise AssertionError(f"{name}: 响应出现禁止字段 {key}")
            assert_no_forbidden(value, name)
    elif isinstance(payload, list):
        for item in payload:
            assert_no_forbidden(item, name)


def run_scenarios(runner: Runner) -> None:
    r = runner

    # ---------------- 认证与用户 ----------------
    r.request("注册新用户", "POST", "/auth/register",
              {"username": "newuser", "password": "NewPass123"}, expect_status=200)
    r.request("重复用户名", "POST", "/auth/register",
              {"username": "newuser", "password": "NewPass123"}, expect_status=409, expect_code=30005)
    r.request("用户名过短", "POST", "/auth/register",
              {"username": "ab", "password": "NewPass123"}, expect_status=400, expect_code=10001)
    r.request("密码过短", "POST", "/auth/register",
              {"username": "shortpw", "password": "1234567"}, expect_status=400, expect_code=10001)
    r.request("注册未知字段", "POST", "/auth/register",
              {"username": "extra", "password": "NewPass123", "role": "ADMIN"},
              expect_status=400, expect_code=10001)

    body = r.request("管理员登录", "POST", "/auth/login",
                     {"username": "admin", "password": "AdminPass123"}, expect_status=200)
    r.tokens["admin"] = body["data"]["accessToken"]
    body = r.request("普通用户登录", "POST", "/auth/login",
                     {"username": "alice", "password": "AlicePass123"}, expect_status=200)
    r.tokens["alice"] = body["data"]["accessToken"]
    r.request("错误密码登录", "POST", "/auth/login",
              {"username": "alice", "password": "WrongPass123"}, expect_status=401, expect_code=20003)
    r.request("登录缺字段", "POST", "/auth/login",
              {"username": "alice"}, expect_status=400, expect_code=10001)
    r.request("禁用账号登录", "POST", "/auth/login",
              {"username": "disabled", "password": "Disabled123"}, expect_status=403, expect_code=20004)
    login = r.request("普通用户再次登录", "POST", "/auth/login",
                      {"username": "alice", "password": "AlicePass123"}, expect_status=200)
    r.tokens["alice"] = login["data"]["accessToken"]
    r.request("刷新令牌成功", "POST", "/auth/refresh",
              {"refreshToken": login["data"]["refreshToken"]}, expect_status=200)

    r.request("当前用户", "GET", "/users/me", token=r.tokens["alice"], expect_status=200)
    r.request("未登录访问", "GET", "/users/me", expect_status=401, expect_code=20001)
    r.request("非法令牌", "GET", "/users/me", token="not-a-token", expect_status=401, expect_code=20001)
    r.request("非法 traceId 被替换", "GET", "/users/me", token=r.tokens["alice"],
              trace="bad-trace", expect_status=200)
    body = r.request("WS 票据", "POST", "/ws/ticket", token=r.tokens["alice"], expect_status=200)
    require(set(body["data"].keys()) == {"ticket", "expiresIn"} and body["data"]["expiresIn"] == 60,
            "WS 票据响应")
    r.ticket = body["data"]["ticket"]

    body = r.request("管理员按状态筛选题目", "GET", "/problems?status=DRAFT",
                     token=r.tokens["admin"], expect_status=200)
    require(body["data"]["total"] == 1 and body["data"]["items"][0]["id"] == 1002, "管理员状态筛选")

    r.request("旧密码错误", "PUT", "/users/me/password",
              {"oldPassword": "WrongOld123", "newPassword": "AlicePass456"},
              token=r.tokens["alice"], expect_status=401, expect_code=20003)
    r.request("修改密码", "PUT", "/users/me/password",
              {"oldPassword": "AlicePass123", "newPassword": "AlicePass456"},
              token=r.tokens["alice"], expect_status=200)
    r.request("改密后旧令牌失效", "GET", "/users/me", token=r.tokens["alice"],
              expect_status=401, expect_code=20002)
    body = r.request("新密码登录", "POST", "/auth/login",
                     {"username": "alice", "password": "AlicePass456"}, expect_status=200)
    r.tokens["alice"] = body["data"]["accessToken"]
    r.request("登出", "POST", "/auth/logout", token=r.tokens["alice"], expect_status=200)
    r.request("登出后令牌失效", "GET", "/users/me", token=r.tokens["alice"],
              expect_status=401, expect_code=20001)
    body = r.request("登出后重新登录", "POST", "/auth/login",
                     {"username": "alice", "password": "AlicePass456"}, expect_status=200)
    r.tokens["alice"] = body["data"]["accessToken"]

    # ---------------- 题目与标签 ----------------
    r.request("标签列表", "GET", "/tags", expect_status=200,
              check=lambda b: require(b["data"][0]["name"] == "dp" and b["data"][1]["name"] == "graph", "标签排序"))
    body = r.request("题目列表", "GET", "/problems", expect_status=200)
    require(body["data"]["total"] == 2 and body["data"]["pageSize"] == 20, "题目列表总数/默认页大小")
    require([item["id"] for item in body["data"]["items"]] == [1005, 1001], "题目列表排序")
    body = r.request("题目列表越界", "GET", "/problems?page=999", expect_status=200)
    require(body["data"]["items"] == [] and body["data"]["total"] == 2, "越界空列表")
    require(r.request("page=0 回默认", "GET", "/problems?page=0", expect_status=200)["data"]["page"] == 1, "page 默认")
    require(r.request("pageSize=0 回默认", "GET", "/problems?pageSize=0", expect_status=200)["data"]["pageSize"] == 20,
            "pageSize 默认")
    require(r.request("pageSize=101 截断", "GET", "/problems?pageSize=101", expect_status=200)["data"]["pageSize"] == 100,
            "pageSize 上限")
    r.request("难度非法", "GET", "/problems?difficulty=IMPOSSIBLE", expect_status=400, expect_code=10001)
    require(r.request("匿名忽略状态", "GET", "/problems?status=DRAFT", expect_status=200)["data"]["total"] == 2,
            "匿名忽略 status")
    require(r.request("关键字检索", "GET", "/problems?keyword=Two", expect_status=200)["data"]["total"] == 1,
            "关键字检索")
    body = r.request("题目详情-登录", "GET", "/problems/1001", token=r.tokens["alice"], expect_status=200)
    require(body["data"]["favorited"] is True and [t["name"] for t in body["data"]["tags"]] == ["dp", "graph"],
            "题目详情收藏/标签")
    require(abs(body["data"]["acceptanceRate"] - 0.5) < 1e-9, "通过率")
    body = r.request("题目详情-匿名", "GET", "/problems/1001", expect_status=200)
    require(body["data"]["favorited"] is False, "匿名 favorited=false")
    r.request("草稿详情-匿名", "GET", "/problems/1002", expect_status=404, expect_code=30001)
    body = r.request("草稿详情-管理员", "GET", "/problems/1002", token=r.tokens["admin"], expect_status=200)
    r.request("已删除题目详情", "GET", "/problems/1004", expect_status=404, expect_code=30001)
    r.request("非法题目编号", "GET", "/problems/abc", expect_status=400, expect_code=10001)
    r.request("题目编号为 0", "GET", "/problems/0", expect_status=400, expect_code=10001)
    r.request("重复收藏", "POST", "/problems/1001/favorite", token=r.tokens["alice"], expect_status=200)
    r.request("取消收藏", "DELETE", "/problems/1001/favorite", token=r.tokens["alice"], expect_status=200)
    r.request("再次收藏", "POST", "/problems/1001/favorite", token=r.tokens["alice"], expect_status=200)
    r.request("收藏不存在题目", "DELETE", "/problems/9999/favorite", token=r.tokens["alice"],
              expect_status=404, expect_code=30001)
    body = r.request("我的收藏", "GET", "/users/me/favorites", token=r.tokens["alice"], expect_status=200)
    require(body["data"]["total"] == 1 and body["data"]["items"][0]["id"] == 1001, "收藏列表")
    require(r.request("收藏分页越界", "GET", "/users/me/favorites?page=2", token=r.tokens["alice"],
                      expect_status=200)["data"]["items"] == [], "收藏越界空列表")

    # ---------------- 后台题目与标签 ----------------
    r.request("普通用户建题", "POST", "/admin/problems",
              {"title": "X", "difficulty": "EASY", "description": "x"},
              token=r.tokens["alice"], expect_status=403, expect_code=20005)
    r.request("匿名建题", "POST", "/admin/problems",
              {"title": "X", "difficulty": "EASY", "description": "x"},
              expect_status=401, expect_code=20001)
    body = r.request("管理员建题", "POST", "/admin/problems",
                     {"title": "New Problem", "difficulty": "HARD", "description": "new desc"},
                     token=r.tokens["admin"], expect_status=200)
    require(body["data"]["id"] == 1006 and body["data"]["status"] == "DRAFT"
            and body["data"]["tags"] == [] and body["data"]["version"] == 1, "建题响应")
    r.request("建题未知字段", "POST", "/admin/problems",
              {"title": "X", "difficulty": "EASY", "description": "x", "extra": 1},
              token=r.tokens["admin"], expect_status=400, expect_code=10001)
    r.request("标题超长", "POST", "/admin/problems",
              {"title": "T" * 101, "difficulty": "EASY", "description": "x"},
              token=r.tokens["admin"], expect_status=400, expect_code=10001)
    r.request("难度非法", "POST", "/admin/problems",
              {"title": "X", "difficulty": "IMPOSSIBLE", "description": "x"},
              token=r.tokens["admin"], expect_status=400, expect_code=10001)
    r.request("时限为 0", "POST", "/admin/problems",
              {"title": "X", "difficulty": "EASY", "description": "x", "timeLimitMs": 0},
              token=r.tokens["admin"], expect_status=400, expect_code=10001)
    r.request("版本冲突", "PUT", "/admin/problems/1006",
              {"title": "New Problem", "difficulty": "HARD", "description": "new desc", "version": 2},
              token=r.tokens["admin"], expect_status=409, expect_code=30003)
    body = r.request("全量编辑", "PUT", "/admin/problems/1006",
                     {"title": "New Problem", "difficulty": "HARD", "description": "new desc",
                      "inputDesc": "in", "outputDesc": "out", "sampleInput": "1", "sampleOutput": "2",
                      "hint": None, "timeLimitMs": 500, "memoryLimitMb": 128, "version": 1},
                     token=r.tokens["admin"], expect_status=200)
    require(body["data"]["version"] == 2 and body["data"]["hint"] is None, "编辑响应")
    body = r.request("仅必填编辑保留可选项", "PUT", "/admin/problems/1006",
                     {"title": "New Problem", "difficulty": "HARD", "description": "new desc", "version": 2},
                     token=r.tokens["admin"], expect_status=200)
    require(body["data"]["version"] == 3 and body["data"]["inputDesc"] == "in"
            and body["data"]["timeLimitMs"] == 500, "省略字段保留旧值")
    body = r.request("发布缺用例", "POST", "/admin/problems/1006/publish",
                     token=r.tokens["admin"], expect_status=409, expect_code=30002)
    require(body["data"]["missingFields"] ==
            ["inputDesc", "outputDesc", "sampleInput", "sampleOutput", "cases"] or
            body["data"]["missingFields"] == ["cases"], "缺少字段列表格式")
    r.request("用例 0 条", "PUT", "/admin/problems/1006/testcases", {"cases": []},
              token=r.tokens["admin"], expect_status=400, expect_code=10006)
    r.request("用例 101 条", "PUT", "/admin/problems/1006/testcases",
              {"cases": [{"caseNo": i + 1, "input": "", "output": ""} for i in range(101)]},
              token=r.tokens["admin"], expect_status=400, expect_code=10006)
    r.request("用例编号重复", "PUT", "/admin/problems/1006/testcases",
              {"cases": [{"caseNo": 1, "input": "a", "output": "a"},
                         {"caseNo": 1, "input": "b", "output": "b"}]},
              token=r.tokens["admin"], expect_status=400, expect_code=10006)
    r.request("用例编号越界", "PUT", "/admin/problems/1006/testcases",
              {"cases": [{"caseNo": 101, "input": "a", "output": "a"}]},
              token=r.tokens["admin"], expect_status=400, expect_code=10006)
    r.request("单条输入超限", "PUT", "/admin/problems/1006/testcases",
              {"cases": [{"caseNo": 1, "input": "a" * 65537, "output": ""}]},
              token=r.tokens["admin"], expect_status=400, expect_code=10006)
    body = r.request("覆盖用例", "PUT", "/admin/problems/1006/testcases",
                     {"cases": [{"caseNo": 1, "input": "1\n", "output": "1\n"},
                                {"caseNo": 2, "input": "2\n", "output": "2\n"}]},
                     token=r.tokens["admin"], expect_status=200)
    require(body["data"]["caseVersion"] == 1 and body["data"]["caseCount"] == 2
            and body["data"]["caseBytes"] == 8, "用例元信息")
    require(set(body["data"].keys()) == {"caseVersion", "caseCount", "caseBytes", "updatedAt"}, "API-25 字段集合")
    body = r.request("用例元信息", "GET", "/admin/problems/1006/testcases/meta",
                     token=r.tokens["admin"], expect_status=200)
    require(set(body["data"].keys()) == {"caseVersion", "caseCount", "caseBytes", "updatedAt"}, "API-26 字段集合")
    body = r.request("再次覆盖用例", "PUT", "/admin/problems/1006/testcases",
                     {"cases": [{"caseNo": 1, "input": "3\n", "output": "3\n"}]},
                     token=r.tokens["admin"], expect_status=200)
    require(body["data"]["caseVersion"] == 2 and body["data"]["caseCount"] == 1, "版本递增")
    r.request("发布成功", "POST", "/admin/problems/1006/publish",
              token=r.tokens["admin"], expect_status=200)
    require(r.request("发布后可公开读取", "GET", "/problems/1006", expect_status=200)["data"]["status"] == "PUBLISHED",
            "发布状态")
    r.request("下架", "POST", "/admin/problems/1006/unpublish",
              token=r.tokens["admin"], expect_status=200)
    r.request("下架后匿名不可见", "GET", "/problems/1006", expect_status=404, expect_code=30001)
    r.request("下架后管理员可见", "GET", "/problems/1006", token=r.tokens["admin"], expect_status=200)
    r.request("重复下架", "POST", "/admin/problems/1006/unpublish",
              token=r.tokens["admin"], expect_status=409, expect_code=30002)
    r.request("逻辑删除", "DELETE", "/admin/problems/1006",
              token=r.tokens["admin"], expect_status=200)
    r.request("删除后管理员不可见", "GET", "/problems/1006", token=r.tokens["admin"],
              expect_status=404, expect_code=30001)
    r.request("重复删除", "DELETE", "/admin/problems/1006",
              token=r.tokens["admin"], expect_status=404, expect_code=30001)

    body = r.request("创建标签", "POST", "/admin/tags", {"name": "math"},
                     token=r.tokens["admin"], expect_status=200)
    require(body["data"]["id"] == 3 and body["data"]["name"] == "math", "创建标签")
    r.request("标签重名", "POST", "/admin/tags", {"name": "math"},
              token=r.tokens["admin"], expect_status=409, expect_code=30005)
    r.request("标签名超长", "POST", "/admin/tags", {"name": "t" * 33},
              token=r.tokens["admin"], expect_status=400, expect_code=10001)
    r.request("重命名标签", "PUT", "/admin/tags/3", {"name": "number-theory"},
              token=r.tokens["admin"], expect_status=200)
    r.request("重命名为已存在", "PUT", "/admin/tags/1", {"name": "number-theory"},
              token=r.tokens["admin"], expect_status=409, expect_code=30005)
    r.request("重命名不存在标签", "PUT", "/admin/tags/9999", {"name": "x"},
              token=r.tokens["admin"], expect_status=404, expect_code=30001)
    r.request("删除标签3", "DELETE", "/admin/tags/3", token=r.tokens["admin"], expect_status=200)
    r.request("删除标签2并解除关联", "DELETE", "/admin/tags/2",
              token=r.tokens["admin"], expect_status=200)
    require([t["name"] for t in r.request("标签删除后详情", "GET", "/problems/1001",
                                          expect_status=200)["data"]["tags"]] == ["dp"], "标签关联解除")
    r.request("重复删除标签", "DELETE", "/admin/tags/2",
              token=r.tokens["admin"], expect_status=404, expect_code=30001)

    # ---------------- 提交 ----------------
    body = r.request("提交代码", "POST", "/submissions",
                     {"problemId": 1001, "language": "cpp", "code": "int main(){}",
                      "idempotencyKey": "alice-key-1"},
                     token=r.tokens["alice"], expect_status=202)
    require(set(body["data"].keys()) == {"publicId", "status", "createdAt"}, "受理字段集合")
    p1 = body["data"]["publicId"]
    r.public_ids["<P1>"] = p1
    r.request("提交限流", "POST", "/submissions",
              {"problemId": 1001, "language": "cpp", "code": "int main(){}",
               "idempotencyKey": "alice-key-fast"},
              token=r.tokens["alice"], expect_status=429, expect_code=10004)
    body = r.request("幂等重放", "POST", "/submissions",
                     {"problemId": 1001, "language": "python", "code": "print(2)",
                      "idempotencyKey": "alice-key-1"},
                     token=r.tokens["alice"], expect_status=202)
    require(body["data"]["publicId"] == p1, "幂等返回首次 publicId")
    body = r.request("普通用户登录-2", "POST", "/auth/login",
                     {"username": "bob", "password": "BobPass123"}, expect_status=200)
    r.tokens["bob"] = body["data"]["accessToken"]
    r.request("幂等键归属他人", "POST", "/submissions",
              {"problemId": 1001, "language": "cpp", "code": "int main(){}",
               "idempotencyKey": "alice-key-1"},
              token=r.tokens["bob"], expect_status=409, expect_code=30004)
    time.sleep(1.2)
    body = r.request("再提交一次", "POST", "/submissions",
                     {"problemId": 1001, "language": "go", "code": "package main",
                      "idempotencyKey": "alice-key-2"},
                     token=r.tokens["alice"], expect_status=202)
    p2 = body["data"]["publicId"]
    r.public_ids["<P2>"] = p2

    body = r.request("提交详情-待判", "GET", "/submissions/" + p1,
                     token=r.tokens["alice"], expect_status=200)
    require(body["data"]["status"] == "PENDING", "待判状态")
    require(set(body["data"].keys()) ==
            {"publicId", "problemId", "problemTitle", "language", "status", "code", "codeLength",
             "timeLimitMs", "memoryLimitMb", "caseVersion", "caseCount", "createdAt"},
            "非终态提交详情字段集合")
    r.request("他人提交详情", "GET", "/submissions/" + p1,
              token=r.tokens["bob"], expect_status=404, expect_code=30001)
    r.request("管理员查看他人提交", "GET", "/submissions/" + p1,
              token=r.tokens["admin"], expect_status=200)
    r.request("匿名查看提交", "GET", "/submissions/" + p1, expect_status=401, expect_code=20001)
    body = r.request("终态提交详情", "GET", "/submissions/01J8ZQ7K3M4N5P6Q7R8S9T0V1W",
                     token=r.tokens["alice"], expect_status=200)
    require(body["data"]["status"] == "ACCEPTED" and len(body["data"]["details"]) == 2
            and body["data"]["judgeTimeMs"] == 42, "终态详情")
    require("detailsTruncated" not in body["data"], "detailsTruncated 未在 false 时出现")

    body = r.request("我的提交分页1", "GET", "/submissions?pageSize=2",
                     token=r.tokens["alice"], expect_status=200)
    require(len(body["data"]["items"]) == 2 and body["data"]["nextCursor"], "提交分页1")
    cursor1 = body["data"]["nextCursor"]
    r.cursor_raw = cursor1
    body = r.request("我的提交分页2", "GET", "/submissions?pageSize=2&cursor=" + cursor1,
                     token=r.tokens["alice"], expect_status=200)
    require(len(body["data"]["items"]) == 2, "提交分页2")
    cursor2 = body["data"]["nextCursor"]
    body = r.request("我的提交分页3", "GET", "/submissions?pageSize=2&cursor=" + cursor2,
                     token=r.tokens["alice"], expect_status=200)
    require(len(body["data"]["items"]) == 1
            and body["data"]["items"][0]["publicId"] == "01J8ZQ7K3M4N5P6Q7R8S9T0V1Z", "归档表衔接")
    body = r.request("按状态筛选提交", "GET", "/submissions?status=ACCEPTED",
                     token=r.tokens["alice"], expect_status=200)
    require(body["data"]["items"] and all(i["status"] == "ACCEPTED" for i in body["data"]["items"]), "状态筛选")
    r.request("非法游标", "GET", "/submissions?cursor=bad", token=r.tokens["alice"],
              expect_status=400, expect_code=10001)
    r.request("非法时间", "GET", "/submissions?from=bad", token=r.tokens["alice"],
              expect_status=400, expect_code=10001)
    r.request("非法题目筛选", "GET", "/submissions?problemId=0", token=r.tokens["alice"],
              expect_status=400, expect_code=10001)
    body = r.request("管理员全量提交", "GET", "/admin/submissions",
                     token=r.tokens["admin"], expect_status=200)
    require(len(body["data"]["items"]) == 6 and body["data"]["nextCursor"] is None, "管理员全量提交")
    r.request("普通用户全量提交", "GET", "/admin/submissions",
              token=r.tokens["alice"], expect_status=403, expect_code=20005)
    body = r.request("管理员按用户筛选", "GET", "/admin/submissions?userId=3",
                     token=r.tokens["admin"], expect_status=200)
    require(len(body["data"]["items"]) == 1 and body["data"]["items"][0]["problemId"] == 1001, "按用户筛选")

    body = r.request("新用户登录", "POST", "/auth/login",
                     {"username": "newuser", "password": "NewPass123"}, expect_status=200)
    r.tokens["newuser"] = body["data"]["accessToken"]
    r.request("提交到不存在题", "POST", "/submissions",
              {"problemId": 9999, "language": "c", "code": "int main(){}",
               "idempotencyKey": "newuser-missing"},
              token=r.tokens["newuser"], expect_status=404, expect_code=30001)
    r.request("提交到草稿题", "POST", "/submissions",
              {"problemId": 1002, "language": "c", "code": "int main(){}",
               "idempotencyKey": "admin-draft"},
              token=r.tokens["admin"], expect_status=409, expect_code=30002)
    r.request("语言不支持", "POST", "/submissions",
              {"problemId": 1001, "language": "rust", "code": "fn main(){}",
               "idempotencyKey": "lang"},
              token=r.tokens["bob"], expect_status=400, expect_code=10003)
    r.request("代码为空", "POST", "/submissions",
              {"problemId": 1001, "language": "c", "code": "", "idempotencyKey": "empty"},
              token=r.tokens["bob"], expect_status=400, expect_code=10001)
    r.request("幂等键缺失", "POST", "/submissions",
              {"problemId": 1001, "language": "c", "code": "int main(){}"},
              token=r.tokens["bob"], expect_status=400, expect_code=10005)
    r.request("幂等键超长", "POST", "/submissions",
              {"problemId": 1001, "language": "c", "code": "int main(){}", "idempotencyKey": "k" * 65},
              token=r.tokens["bob"], expect_status=400, expect_code=10005)
    r.request("代码超长", "POST", "/submissions",
              {"problemId": 1001, "language": "c", "code": "a" * 65537, "idempotencyKey": "long-code"},
              token=r.tokens["bob"], expect_status=400, expect_code=10002)
    body = r.request("代码 64KB 边界", "POST", "/submissions",
                     {"problemId": 1001, "language": "c", "code": "a" * 65536,
                      "idempotencyKey": "exact-code"},
                     token=r.tokens["bob"], expect_status=202)
    p3 = body["data"]["publicId"]
    r.public_ids["<P3>"] = p3
    body = r.request("64KB 提交详情", "GET", "/submissions/" + p3,
                     token=r.tokens["bob"], expect_status=200)
    require(body["data"]["codeLength"] == 65536, "codeLength 边界")

    # ---------------- 统计与后台用户 ----------------
    body = r.request("我的统计", "GET", "/users/me/stats", token=r.tokens["alice"], expect_status=200)
    require(body["data"] == {"submitCount": 2, "solvedCount": 1}, "用户统计")
    body = r.request("平台概览", "GET", "/stats/overview", expect_status=200)
    data = body["data"]
    require(data["userCount"] == 5 and data["problemCount"] == 2 and data["submissionCount"] == 7
            and data["acceptedSubmissionCount"] == 2, "概览计数")
    require(data["difficultyDistribution"] == {"EASY": 1, "MEDIUM": 1, "HARD": 0}, "难度分布")
    body = r.request("后台用户列表", "GET", "/admin/users", token=r.tokens["admin"], expect_status=200)
    require(body["data"]["total"] == 5 and [u["id"] for u in body["data"]["items"]] == [5, 4, 3, 2, 1],
            "后台用户排序")
    require(r.request("禁用状态筛选", "GET", "/admin/users?status=DISABLED",
                      token=r.tokens["admin"], expect_status=200)["data"]["total"] == 1, "用户状态筛选")
    require(r.request("角色筛选", "GET", "/admin/users?role=ADMIN",
                      token=r.tokens["admin"], expect_status=200)["data"]["total"] == 1, "用户角色筛选")
    require(r.request("关键字筛选", "GET", "/admin/users?keyword=ali",
                      token=r.tokens["admin"], expect_status=200)["data"]["total"] == 1, "用户关键字筛选")
    r.request("启用禁用账号", "PUT", "/admin/users/4/status", {"status": "ACTIVE"},
              token=r.tokens["admin"], expect_status=200)
    body = r.request("禁用账号登录-2", "POST", "/auth/login",
                     {"username": "disabled", "password": "Disabled123"}, expect_status=200)
    r.tokens["disabled"] = body["data"]["accessToken"]
    r.request("管理员禁用自己", "PUT", "/admin/users/1/status", {"status": "DISABLED"},
              token=r.tokens["admin"], expect_status=409, expect_code=30002)
    r.request("禁用不存在用户", "PUT", "/admin/users/9999/status", {"status": "ACTIVE"},
              token=r.tokens["admin"], expect_status=404, expect_code=30001)
    r.request("非法用户状态", "PUT", "/admin/users/4/status", {"status": "SLEEPING"},
              token=r.tokens["admin"], expect_status=400, expect_code=10001)
    r.request("再次禁用账号", "PUT", "/admin/users/4/status", {"status": "DISABLED"},
              token=r.tokens["admin"], expect_status=200)
    r.request("禁用后旧令牌版本失效", "GET", "/users/me", token=r.tokens["disabled"],
              expect_status=401, expect_code=20002)
    r.request("禁用后登录失败", "POST", "/auth/login",
              {"username": "disabled", "password": "Disabled123"}, expect_status=403, expect_code=20004)

    body = r.request("健康与积压", "GET", "/admin/health", token=r.tokens["admin"], expect_status=200)
    require(body["data"]["status"] == "UP" and body["data"]["queueBacklog"] == 3
            and body["data"]["dlqCount"] == 1 and body["data"]["heartbeatMissing"] == 0, "健康响应")
    require(set(body["data"].keys()) ==
            {"status", "queueBacklog", "pelOldestSeconds", "heartbeatMissing", "dlqCount", "checkedAt"},
            "健康字段集合")
    body = r.request("死信列表", "GET", "/admin/dlq", token=r.tokens["admin"], expect_status=200)
    require(body["data"]["total"] == 1 and len(body["data"]["items"]) == 1, "死信列表")
    require(set(body["data"]["items"][0].keys()) ==
            {"messageId", "owner", "stream", "reason", "failedAt"}, "死信字段集合")
    r.request("普通用户健康", "GET", "/admin/health", token=r.tokens["alice"],
              expect_status=403, expect_code=20005)
    r.request("死信分页越界", "GET", "/admin/dlq?page=9", token=r.tokens["admin"], expect_status=200,
              check=lambda b: require(b["data"]["items"] == [] and b["data"]["total"] == 1, "死信越界空列表"))


def require(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def run_backend(name: str, port: int) -> list[dict[str, Any]]:
    reset_and_seed(name)
    backend = Backend(name, port)
    runner = Runner(backend)
    try:
        backend.start()
        run_scenarios(runner)
    finally:
        backend.stop()
    path = TMP / f"transcript-{name}.json"
    path.write_text(json.dumps(runner.records, ensure_ascii=False, indent=2), encoding="utf-8")
    out(f"[done] {name}: {len(runner.records)} 个场景，记录 {path}")
    return runner.records


def diff(a: Any, b: Any, path: str = "$") -> list[str]:
    issues: list[str] = []
    if isinstance(a, dict) and isinstance(b, dict):
        a_keys, b_keys = set(a.keys()), set(b.keys())
        if a_keys != b_keys:
            missing = sorted(a_keys - b_keys)
            extra = sorted(b_keys - a_keys)
            issues.append(f"{path}: 字段集合不一致，缺失={missing}，多出={extra}")
        for key in sorted(a_keys & b_keys):
            issues.extend(diff(a[key], b[key], f"{path}.{key}"))
        return issues
    if isinstance(a, list) and isinstance(b, list):
        if len(a) != len(b):
            issues.append(f"{path}: 数组长度不一致 {len(a)} != {len(b)}")
            return issues
        for index, (left, right) in enumerate(zip(a, b)):
            issues.extend(diff(left, right, f"{path}[{index}]"))
        return issues
    if isinstance(a, bool) or isinstance(b, bool):
        if a is not b:
            issues.append(f"{path}: 布尔值不一致 {a!r} != {b!r}")
        return issues
    if isinstance(a, (int, float)) and isinstance(b, (int, float)):
        if abs(float(a) - float(b)) > 1e-9:
            issues.append(f"{path}: 数值不一致 {a!r} != {b!r}")
        return issues
    if type(a) is not type(b) and not (a is None or b is None):
        issues.append(f"{path}: 类型不一致 {type(a).__name__} != {type(b).__name__}")
        return issues
    if a != b:
        issues.append(f"{path}: 值不一致 {a!r} != {b!r}")
    return issues


def compare(transcripts: dict[str, list[dict[str, Any]]]) -> bool:
    names = list(transcripts)
    if len(names) < 2:
        out("[compare] 只有一个后端记录，跳过比对")
        return True
    baseline_name = names[0]
    baseline = transcripts[baseline_name]
    ok = True
    for other_name in names[1:]:
        other = transcripts[other_name]
        if len(baseline) != len(other):
            out(f"[compare] {baseline_name} 场景数 {len(baseline)} != {other_name} {len(other)}")
            ok = False
            continue
        for index, (left, right) in enumerate(zip(baseline, other)):
            issues = diff(left, right, f"$[{index}]")
            if issues:
                ok = False
                out(f"[compare] 场景 #{index} {left.get('request', {}).get('method')} "
                    f"{left.get('request', {}).get('path')} ({left.get('name')}) 不一致：")
                for issue in issues[:12]:
                    out("  - " + issue)
                if len(issues) > 12:
                    out(f"  ... 其余 {len(issues) - 12} 条省略")
    if ok:
        out(f"[compare] 三栈记录完全一致：{len(baseline)} 个场景，字段集合/类型/排序/分页/空值/时间/文案全部相同")
    return ok


def build_backends(names: list[str], no_build: bool) -> None:
    gateway = TMP / "oj-gateway.exe"
    if not no_build or not gateway.exists():
        out("[build] 编译网关")
        subprocess.run(["go", "build", "-o", str(gateway), "./cmd/oj-gateway"],
                       cwd=str(ROOT / "packages" / "oj-gateway"), check=True)
    if no_build:
        return
    if "go" in names:
        out("[build] 编译 Go 后端")
        subprocess.run(["go", "build", "-o", str(TMP / "oj-server.exe"), "./cmd/oj-server"],
                       cwd=str(ROOT / "packages" / "oj-go"), check=True)
    if "spring" in names:
        out("[build] 打包 SpringBoot")
        mvn = shutil.which("mvn") or shutil.which("mvn.cmd") or "mvn.cmd"
        subprocess.run([mvn, "-q", "-DskipTests", "package"],
                       cwd=str(ROOT / "packages" / "oj-spring"), check=True)


def start_gateway() -> subprocess.Popen:
    env = os.environ.copy()
    env.update({
        "PORT": str(GATEWAY_PORT), "OJ_ENV": "dev", "BACKEND_TARGET": "go",
        "OJ_BACKEND_GO_URL": "http://127.0.0.1:18081",
        "OJ_BACKEND_SPRING_URL": "http://127.0.0.1:18082",
        "OJ_BACKEND_FASTAPI_URL": "http://127.0.0.1:18083",
        "JWT_SECRET": JWT_SECRET,
        "GATEWAY_RATE_LIMIT_RPS": "1000",
        "GATEWAY_RATE_LIMIT_BURST": "2000",
    })
    log = open(TMP / "gateway.log", "w", encoding="utf-8", errors="replace")
    proc = subprocess.Popen([str(TMP / "oj-gateway.exe")], cwd=str(ROOT / "packages" / "oj-gateway"),
                            env=env, stdout=log, stderr=subprocess.STDOUT)
    deadline = time.time() + 60
    while time.time() < deadline:
        if proc.poll() is not None:
            log.close()
            raise RuntimeError("网关启动失败：\n" +
                               (TMP / "gateway.log").read_text(encoding="utf-8", errors="replace")[-2000:])
        try:
            with urllib.request.urlopen(f"http://127.0.0.1:{GATEWAY_PORT}/healthz", timeout=2) as resp:
                if resp.status == 200:
                    out(f"[start] 网关 :{GATEWAY_PORT}（X-OJ-Backend 分流 go/spring/fastapi）")
                    return proc
        except Exception:
            pass
        time.sleep(0.3)
    raise RuntimeError("网关启动超时")


def stop_gateway(proc: subprocess.Popen) -> None:
    if proc.poll() is None:
        if os.name == "nt":
            subprocess.run(["taskkill", "/F", "/T", "/PID", str(proc.pid)],
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
        else:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
    time.sleep(0.3)


def main() -> int:
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    parser = argparse.ArgumentParser()
    parser.add_argument("--only", choices=["go", "spring", "fastapi"])
    parser.add_argument("--no-build", action="store_true")
    parser.add_argument("--compare-only", action="store_true")
    args = parser.parse_args()

    ports = {"go": 18081, "spring": 18082, "fastapi": 18083}
    transcripts: dict[str, list[dict[str, Any]]] = {}
    if args.compare_only:
        for name in ports:
            path = TMP / f"transcript-{name}.json"
            if path.exists():
                transcripts[name] = json.loads(path.read_text(encoding="utf-8"))
        return 0 if compare(transcripts) else 1

    names = [args.only] if args.only else list(ports)
    build_backends(names, args.no_build)
    gateway = start_gateway()
    failed = False
    try:
        for name in names:
            try:
                transcripts[name] = run_backend(name, ports[name])
            except Exception as exc:  # noqa: BLE001
                failed = True
                out(f"[fail] {name}: {exc}")
                break
    finally:
        stop_gateway(gateway)
    if failed:
        return 1
    if len(names) > 1:
        return 0 if compare(transcripts) else 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
