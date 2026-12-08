"""ACM-OJ FastAPI 异步单体骨架。

模块边界固定为 user、problem、submission、judge、notify、statistic、auth，
数据访问集中在 db 与 queue；34 个接口在 M4 按 openapi.yaml 实现。
"""

from fastapi import FastAPI

app = FastAPI(
    title="ACM-OJ FastAPI",
    version="0.1.0",
    description="ACM-OJ V1 三套等价后端之一，契约唯一来源为 packages/oj-common/proto/openapi.yaml。",
)


@app.get("/healthz", tags=["internal"])
async def healthz() -> dict[str, str]:
    """进程级健康探针；业务健康与积压查询在 M4 实现为 API-31。"""
    return {"status": "ok", "service": "oj-fastapi"}
