"""ACM-OJ FastAPI 单体入口。

模块边界固定为 user、problem、submission、judge、notify、statistic、auth，
数据访问集中在 db 与 queue；34 个接口按 openapi.yaml 逐一注册，行为与 oj-go 等价。
"""

import asyncio
import logging
from contextlib import asynccontextmanager
from typing import Any, Callable

from fastapi import FastAPI, Request, WebSocket
from starlette.concurrency import run_in_threadpool

from app import constants
from app.auth import handler as auth_handler
from app.envelope import (
    ApiError,
    TRACE_HEADER,
    json_response,
    resolve_trace_id,
)
from app.notify import handler as notify_handler
from app.problem import handler as problem_handler
from app.runtime import Runtime, get_runtime, set_runtime
from app.statistic import handler as statistic_handler
from app.submission import handler as submission_handler
from app.user import handler as user_handler

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s %(levelname)s %(name)s %(message)s",
)
log = logging.getLogger("app.main")


@asynccontextmanager
async def lifespan(_app: FastAPI):
    runtime = Runtime()
    set_runtime(runtime)
    runtime.log_startup()
    tasks = [
        asyncio.create_task(runtime.consumer.run()),
        asyncio.create_task(runtime.subscriber.run()),
    ]
    try:
        yield
    finally:
        for task in tasks:
            task.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)
        await runtime.close()


app = FastAPI(
    title="ACM-OJ FastAPI",
    version="0.1.0",
    description="ACM-OJ V1 三套等价后端之一，契约唯一来源为 packages/oj-common/proto/openapi.yaml。",
    lifespan=lifespan,
)


@app.middleware("http")
async def trace_middleware(request: Request, call_next: Callable[[Request], Any]):
    trace_id = resolve_trace_id(request.headers.get(TRACE_HEADER))
    request.state.trace_id = trace_id
    request.state.extra_headers = None
    response = await call_next(request)
    response.headers[TRACE_HEADER] = trace_id
    return response


def endpoint_for(handler: Callable[..., tuple[int, int, str, Any]]):
    """把手写 handler 包装成端点：手工读 body、统一信封与异常映射。"""

    async def endpoint(request: Request):
        trace_id = getattr(request.state, "trace_id", None) or resolve_trace_id(
            request.headers.get(TRACE_HEADER)
        )
        body = await request.body()
        try:
            status, code, message, data = await run_in_threadpool(
                handler, get_runtime(), request, body
            )
        except ApiError as exc:
            http_status, message = constants.error_info(exc.code)
            status, code, data = http_status, exc.code, exc.data
        except Exception:  # 未预期异常统一 90001
            log.exception("unhandled error: path=%s", request.url.path)
            status, code, message, data = (
                500,
                constants.CODE_INTERNAL,
                constants.error_info(constants.CODE_INTERNAL)[1],
                None,
            )
        extra_headers = getattr(request.state, "extra_headers", None)
        return json_response(status, code, message, data, trace_id, extra_headers)

    return endpoint


def route(method: str, path: str, handler: Callable[..., Any]) -> None:
    app.add_api_route("/api/v1" + path, endpoint_for(handler), methods=[method])


# ---------------------------------------------------------------- 公开接口
route("POST", "/auth/register", auth_handler.register)
route("POST", "/auth/login", auth_handler.login)
route("POST", "/auth/refresh", auth_handler.refresh)
route("GET", "/problems", problem_handler.list_problems)
route("GET", "/problems/{id}", problem_handler.get_problem)
route("GET", "/tags", problem_handler.list_tags)
route("GET", "/stats/overview", statistic_handler.overview)

# ---------------------------------------------------------------- 登录接口
route("POST", "/auth/logout", auth_handler.logout)
route("GET", "/users/me", user_handler.me)
route("PUT", "/users/me/password", user_handler.change_password)
route("GET", "/users/me/favorites", user_handler.favorites)
route("GET", "/users/me/stats", user_handler.stats)
route("POST", "/problems/{id}/favorite", user_handler.favorite)
route("DELETE", "/problems/{id}/favorite", user_handler.unfavorite)
route("POST", "/submissions", submission_handler.create)
route("GET", "/submissions", submission_handler.list_submissions)
route("GET", "/submissions/{publicId}", submission_handler.detail)
route("POST", "/ws/ticket", notify_handler.ticket)

# ---------------------------------------------------------------- 管理后台
route("POST", "/admin/problems", problem_handler.admin_create)
route("PUT", "/admin/problems/{id}", problem_handler.admin_update)
route("DELETE", "/admin/problems/{id}", problem_handler.admin_delete)
route("POST", "/admin/problems/{id}/publish", problem_handler.admin_publish)
route("POST", "/admin/problems/{id}/unpublish", problem_handler.admin_unpublish)
route("PUT", "/admin/problems/{id}/testcases", problem_handler.admin_replace_test_cases)
route("GET", "/admin/problems/{id}/testcases/meta", problem_handler.admin_test_case_meta)
route("GET", "/admin/users", user_handler.admin_list)
route("PUT", "/admin/users/{id}/status", user_handler.admin_update_status)
route("POST", "/admin/tags", problem_handler.admin_create_tag)
route("PUT", "/admin/tags/{id}", problem_handler.admin_rename_tag)
route("DELETE", "/admin/tags/{id}", problem_handler.admin_delete_tag)
route("GET", "/admin/submissions", submission_handler.admin_list_submissions)
route("GET", "/admin/health", statistic_handler.health)
route("GET", "/admin/dlq", statistic_handler.dlq)


@app.websocket("/api/v1/ws")
async def ws_connect(websocket: WebSocket) -> None:
    runtime = get_runtime()
    if runtime is None:
        await websocket.close(code=1011)
        return
    await notify_handler.connect(runtime, websocket)


@app.get("/healthz", tags=["internal"])
async def healthz() -> dict[str, Any]:
    runtime = get_runtime()
    return {
        "status": "ok",
        "service": "oj-fastapi",
        "wsConnections": runtime.hub.count() if runtime else 0,
    }
