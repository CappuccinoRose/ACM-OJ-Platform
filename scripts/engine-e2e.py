#!/usr/bin/env python3
"""判题引擎真实 Redis/MySQL 端到端验证（M3 遗留项，M4 复验）。

链路：
  HTTP 提交 -> Go 后端写 submit_record + XADD judge:tasks:go
  -> 判题引擎容器（Docker Desktop，真实 Docker 沙箱）读 oj_judge.test_case
  -> 编译执行 python 代码 -> XADD judge:results:go
  -> Go 后端结果消费者落库 -> HTTP 轮询看到 ACCEPTED
并校验用例结果、用户/题目计数、心跳与 PEL 清理。

前置：
  - Docker Desktop 可用（Linux 容器，cgroup v2），容器 oj-mysql-dd / oj-redis-dd
    分别暴露 3307（MySQL 8.0，已迁移授权）与 6379（Redis 7）；
  - Windows 侧可编译 Go 后端与 Linux 判题引擎二进制；
  - 判题镜像 oj-judge-python:m3 不存在时脚本会自动构建。

用法：python scripts/engine-e2e.py
环境变量：E2E_MYSQL_PORT（3307）、E2E_REDIS_PORT（6379）、
          E2E_MYSQL_CONTAINER（oj-mysql-dd）、E2E_REDIS_CONTAINER（oj-redis-dd）。
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

import bcrypt
import pymysql
import redis

ROOT = Path(__file__).resolve().parent.parent
TMP = ROOT / ".tmp" / "contract"
TMP.mkdir(parents=True, exist_ok=True)

DB_HOST = "127.0.0.1"
DB_PORT = int(os.environ.get("E2E_MYSQL_PORT", "3307"))
DB_USER = "root"
DB_PASSWORD = "dev_root_password"
REDIS_PORT = int(os.environ.get("E2E_REDIS_PORT", "6379"))
MYSQL_CONTAINER = os.environ.get("E2E_MYSQL_CONTAINER", "oj-mysql-dd")
REDIS_CONTAINER = os.environ.get("E2E_REDIS_CONTAINER", "oj-redis-dd")
BASE = "http://127.0.0.1:18081/api/v1"
ENGINE_CONTAINER = "oj-engine-e2e"
BACKEND_LOG = TMP / "e2e-backend.log"
ENGINE_IMAGE = "oj-judge-python:m3"
ENGINE_BINARY = TMP / "oj-judger-linux"


def out(message: str) -> None:
    print(message, flush=True)


def docker(args: list[str], timeout: int = 120, check: bool = True) -> subprocess.CompletedProcess:
    return subprocess.run(["docker", *args], capture_output=True, text=True,
                          encoding="utf-8", errors="replace", timeout=timeout, check=check)


def db():
    return pymysql.connect(host=DB_HOST, port=DB_PORT, user=DB_USER, password=DB_PASSWORD,
                           charset="utf8mb4", autocommit=True, connect_timeout=10,
                           cursorclass=pymysql.cursors.DictCursor)


def seed() -> None:
    conn = db()
    try:
        with conn.cursor() as cur:
            for table in ("problem_tag", "problem_favorite", "submit_record_archive",
                          "submit_record", "tag", "problem", "user"):
                cur.execute(f"TRUNCATE TABLE `oj`.`{table}`")
            cur.execute("TRUNCATE TABLE `oj_judge`.`test_case`")
            password = bcrypt.hashpw(b"AlicePass123", bcrypt.gensalt(rounds=10)).decode()
            cur.execute(
                "INSERT INTO `oj`.`user` (id, username, password_hash, role, status, token_version,"
                " submit_count, solved_count, last_login_at, created_at, updated_at)"
                " VALUES (2,'alice',%s,0,1,1,0,0,NULL,'2026-11-01 09:00:00.000','2026-11-01 09:00:00.000')",
                (password,),
            )
            cur.execute(
                "INSERT INTO `oj`.`tag` (id, name, created_at) VALUES (1,'dp','2026-11-01 09:00:00.000')"
            )
            cur.execute(
                "INSERT INTO `oj`.`problem` (id, title, difficulty, description, input_desc, output_desc,"
                " sample_input, sample_output, hint, time_limit_ms, memory_limit_mb, case_version, case_count,"
                " case_bytes, case_updated_at, status, version, submit_count, accepted_count, is_deleted,"
                " created_by, created_at, updated_at) VALUES"
                " (1001,'A+B',1,'读入两个整数输出和','两个整数','和','1 2\\n','3\\n','直接相加',"
                "  2000,256,1,2,8,'2026-12-01 09:30:00.000',1,1,0,0,0,2,"
                "  '2026-11-01 10:00:00.000','2026-12-01 10:00:00.000')"
            )
            cur.execute(
                "INSERT INTO `oj`.`problem_tag` (problem_id, tag_id, created_at)"
                " VALUES (1001,1,'2026-11-01 10:00:00.000')"
            )
            cur.executemany(
                "INSERT INTO `oj_judge`.`test_case` (problem_id, case_version, case_no, input_data, output_data)"
                " VALUES (1001,1,%s,%s,%s)",
                [(1, "1 2\n", "3\n"), (2, "2 3\n", "5\n")],
            )
    finally:
        conn.close()
    for index in range(4):
        client = redis.Redis(host=DB_HOST, port=REDIS_PORT, db=index)
        client.flushdb()
        client.close()
    out("[seed] MySQL 业务/判题库与 Redis 0-3 已重置")


def build() -> None:
    server = TMP / "oj-server.exe"
    if not server.exists():
        out("[build] 编译 Go 后端")
        subprocess.run(["go", "build", "-o", str(server), "./cmd/oj-server"],
                       cwd=str(ROOT / "packages" / "oj-go"), check=True)
    if not ENGINE_BINARY.exists():
        out("[build] 交叉编译 Linux 判题引擎")
        env = os.environ.copy()
        env.update({"GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "0"})
        subprocess.run(["go", "build", "-o", str(ENGINE_BINARY), "./cmd/oj-judger"],
                       cwd=str(ROOT / "packages" / "oj-judger"), env=env, check=True)


def image_id() -> str:
    result = docker(["image", "inspect", "--format", "{{.Id}}", ENGINE_IMAGE], check=False)
    if result.returncode != 0:
        out(f"[build] 构建 {ENGINE_IMAGE}")
        docker(["build", "-t", ENGINE_IMAGE, str(ROOT / "packages" / "oj-judger" / "images" / "python")],
               timeout=900)
        result = docker(["image", "inspect", "--format", "{{.Id}}", ENGINE_IMAGE])
    return result.stdout.strip()


def start_backend() -> subprocess.Popen:
    env = os.environ.copy()
    env.update({
        "PORT": "18081", "DB_HOST": DB_HOST, "DB_PORT": str(DB_PORT), "DB_NAME": "oj",
        "DB_USER": "oj_app", "DB_PASSWORD": "dev_app_password",
        "REDIS_ADDR": f"127.0.0.1:{REDIS_PORT}", "JWT_SECRET": "e2e-secret",
        "BACKEND_TARGET": "go", "SNOWFLAKE_WORKER_ID": "1", "TZ": "Asia/Shanghai",
        "GIN_MODE": "release",
    })
    log = open(BACKEND_LOG, "w", encoding="utf-8", errors="replace")
    proc = subprocess.Popen([str(TMP / "oj-server.exe")], cwd=str(ROOT / "packages" / "oj-go"),
                            env=env, stdout=log, stderr=subprocess.STDOUT)
    deadline = time.time() + 60
    while time.time() < deadline:
        if proc.poll() is not None:
            log.close()
            raise RuntimeError("Go 后端启动失败：\n" + BACKEND_LOG.read_text(encoding="utf-8", errors="replace")[-2000:])
        try:
            with urllib.request.urlopen("http://127.0.0.1:18081/healthz", timeout=2) as resp:
                if resp.status == 200:
                    out("[start] Go 后端 :18081")
                    return proc
        except Exception:
            pass
        time.sleep(0.5)
    raise RuntimeError("Go 后端启动超时")


def stop_backend(proc: subprocess.Popen) -> None:
    if proc.poll() is None:
        subprocess.run(["taskkill", "/F", "/T", "/PID", str(proc.pid)],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
    time.sleep(0.5)


def start_engine() -> None:
    digest = image_id()
    envs = {
        "ENGINE_OWNER": "go",
        "ENGINE_ALLOWED_OWNERS": "go,spring,fastapi",
        "ENGINE_SLOTS": "1",
        "ENGINE_TASK_STREAMS": "judge:tasks:go",
        "ENGINE_CONSUMER_GROUP": "judge-workers-go",
        "ENGINE_CONSUMER_NAME": "e2e",
        "REDIS_ADDR": f"host.docker.internal:{REDIS_PORT}",
        "REDIS_DB_QUEUE": "1",
        "JUDGE_DB_HOST": "host.docker.internal",
        "JUDGE_DB_PORT": str(DB_PORT),
        "JUDGE_DB_NAME": "oj_judge",
        "JUDGE_DB_USER": "oj_engine_ro",
        "JUDGE_DB_PASSWORD": "dev_engine_password",
        "JUDGE_IMAGE_C": digest,
        "JUDGE_IMAGE_CPP": digest,
        "JUDGE_IMAGE_JAVA": digest,
        "JUDGE_IMAGE_PYTHON": digest,
        "JUDGE_IMAGE_GO": digest,
        "ENGINE_TOTAL_TIMEOUT_MS": "20000",
        "ENGINE_COMPILE_TIMEOUT_MS": "10000",
        "JUDGE_IO_DEVICE": "/dev/sda",
    }
    docker(["rm", "-f", ENGINE_CONTAINER], check=False)
    args = [
        "run", "-d", "--name", ENGINE_CONTAINER,
        "-v", "/var/run/docker.sock:/var/run/docker.sock",
        "-v", "/sys/fs/cgroup:/sys/fs/cgroup:ro",
        "--mount", f"type=bind,source={ENGINE_BINARY},target=/usr/local/bin/oj-judger",
    ]
    for key, value in envs.items():
        args.extend(["-e", f"{key}={value}"])
    args.extend(["alpine:3.20", "/bin/sh", "-c",
                 "chmod +x /usr/local/bin/oj-judger && exec /usr/local/bin/oj-judger"])
    docker(args)
    deadline = time.time() + 60
    while time.time() < deadline:
        logs = docker(["logs", ENGINE_CONTAINER], check=False)
        text = (logs.stdout or "") + (logs.stderr or "")
        if "judge engine boot" in text:
            out("[start] 判题引擎容器已启动：")
            for line in text.strip().splitlines()[-3:]:
                out("  " + line)
            return
        if any(marker in text for marker in ("invalid config", "sandbox unavailable", "docker unavailable",
                                             "judge images unavailable", "open judge db")):
            raise RuntimeError("判题引擎启动失败：\n" + text[-3000:])
        status = docker(["inspect", "-f", "{{.State.Status}}", ENGINE_CONTAINER], check=False).stdout.strip()
        if status in {"exited", "dead"}:
            raise RuntimeError("判题引擎容器退出：\n" + text[-3000:])
        time.sleep(1)
    raise RuntimeError("判题引擎启动超时：\n" +
                       ((docker(["logs", ENGINE_CONTAINER], check=False).stdout or "")[-3000:]))


def stop_engine() -> None:
    # 先优雅停止，让引擎 pool.Close 销毁预热容器，再强制清理。
    docker(["stop", "-t", "20", ENGINE_CONTAINER], check=False)
    docker(["rm", "-f", ENGINE_CONTAINER], check=False)
    leftover = docker(["ps", "-a", "--filter", "name=oj-judge-c-", "--format", "{{.Names}}"],
                      check=False).stdout.strip()
    for name in leftover.splitlines():
        if name.strip():
            docker(["rm", "-f", name.strip()], check=False)


def http(method: str, path: str, body=None, token: str | None = None) -> tuple[int, dict]:
    data = json.dumps(body, ensure_ascii=False).encode() if body is not None else None
    request = urllib.request.Request(BASE + path, data=data, method=method)
    request.add_header("Content-Type", "application/json")
    if token:
        request.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(request, timeout=15) as response:
            return response.status, json.loads(response.read().decode())
    except urllib.error.HTTPError as exc:
        return exc.code, json.loads(exc.read().decode())


def wait_terminal(public_id: str, token: str, timeout: int = 90) -> dict:
    deadline = time.time() + timeout
    last = {}
    while time.time() < deadline:
        status, body = http("GET", "/submissions/" + public_id, token=token)
        if status == 200:
            last = body["data"]
            if last["status"] not in {"PENDING", "JUDGING"}:
                return last
        time.sleep(0.5)
    raise RuntimeError(f"判题超时，最后状态：{json.dumps(last, ensure_ascii=False)[:800]}")


def main() -> int:
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    if not shutil.which("docker"):
        out("FAIL 未找到 docker 命令")
        return 1
    backend = None
    try:
        seed()
        build()
        backend = start_backend()
        start_engine()

        status, body = http("POST", "/auth/login", {"username": "alice", "password": "AlicePass123"})
        if status != 200:
            raise RuntimeError(f"登录失败 {status} {body}")
        token = body["data"]["accessToken"]
        code = "a,b=map(int,input().split())\nprint(a+b)\n"
        status, body = http("POST", "/submissions",
                            {"problemId": 1001, "language": "python", "code": code,
                             "idempotencyKey": "e2e-engine-1"}, token)
        if status != 202:
            raise RuntimeError(f"提交未被受理 {status} {body}")
        public_id = body["data"]["publicId"]
        out(f"[submit] {public_id} 已入队，等待容器沙箱判题...")

        detail = wait_terminal(public_id, token)
        out(f"[result] status={detail['status']} timeMs={detail.get('judgeTimeMs')} "
            f"memoryKb={detail.get('judgeMemoryKb')}")
        details = detail.get("details", [])
        for item in details:
            out(f"  case {item.get('caseNo')}: {item.get('status')} {item.get('timeMs')}ms {item.get('memoryKb')}KB")
        if detail["status"] != "ACCEPTED":
            raise RuntimeError(f"判题结果不是 ACCEPTED：{json.dumps(detail, ensure_ascii=False)[:800]}")
        if len(details) != 2 or any(item.get("status") != "ACCEPTED" for item in details):
            raise RuntimeError("用例结果不符")
        if not detail.get("judgeMemoryKb") or detail["judgeMemoryKb"] <= 0:
            raise RuntimeError("未采集到 cgroup 内存峰值")

        status, stats = http("GET", "/users/me/stats", token=token)
        if stats["data"] != {"submitCount": 1, "solvedCount": 1}:
            raise RuntimeError(f"用户统计不符：{stats['data']}")
        status, problem = http("GET", "/problems/1001", token=token)
        if problem["data"]["submitCount"] != 1 or problem["data"]["acceptedCount"] != 1:
            raise RuntimeError(f"题目统计不符：{problem['data']}")
        status, overview = http("GET", "/stats/overview")
        if overview["data"]["submissionCount"] != 1 or overview["data"]["acceptedSubmissionCount"] != 1:
            raise RuntimeError(f"概览统计不符：{overview['data']}")

        conn = db()
        try:
            with conn.cursor() as cur:
                cur.execute("SELECT status, judge_time_ms, judge_memory_kb, case_count,"
                            " judge_started_at, judge_finished_at FROM `oj`.`submit_record`"
                            " WHERE public_id=%s", (public_id,))
                row = cur.fetchone()
        finally:
            conn.close()
        if not row or row["status"] != 2 or row["judge_finished_at"] is None:
            raise RuntimeError(f"落库状态不符：{row}")

        time.sleep(2)  # 等待结果消费者 XACK 与心跳清理完成
        pending = docker(["exec", REDIS_CONTAINER, "redis-cli", "-n", "1",
                          "XPENDING", "judge:results:go", "result-workers-go"], check=False)
        heartbeat = docker(["exec", REDIS_CONTAINER, "redis-cli", "-n", "1",
                            "KEYS", "judge:heartbeat:*"], check=False)
        pending_text = (pending.stdout or "").strip()
        heartbeat_text = (heartbeat.stdout or "").strip()
        out(f"[redis] result PEL={pending_text or '空'}，heartbeat={heartbeat_text or '空'}")
        if pending_text and not pending_text.startswith("0"):
            raise RuntimeError("结果消费组仍有未确认消息")
        if heartbeat_text:
            raise RuntimeError("判题结束后仍残留心跳键")

        out("\nPASS 引擎真实 Redis/MySQL + Docker Desktop 沙箱端到端判题成功")
        out("证据：submit_record.status=2，两条用例 ACCEPTED，cgroup 内存峰值已采集，"
            "用户/题目/概览计数已累加，PEL 已清空，心跳已过期删除")
        return 0
    except Exception as exc:  # noqa: BLE001
        out(f"\nFAIL {exc}")
        return 1
    finally:
        stop_engine()
        if backend is not None:
            stop_backend(backend)


if __name__ == "__main__":
    sys.exit(main())
