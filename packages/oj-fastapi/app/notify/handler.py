"""WS 票据与连接：一次性票据、订阅归属校验、每 30 秒心跳。"""

from __future__ import annotations

import asyncio
import json
import logging
import re
from typing import Any

from fastapi import WebSocket
from starlette.websockets import WebSocketDisconnect

from app import constants
from app.auth import deps
from app.db.store import NotFound
from app.notify.hub import Client
from app.schemas import dto

log = logging.getLogger(__name__)

PUBLIC_ID_PATTERN = re.compile(constants.ULID_PATTERN)


def ticket(rt: Any, request: Any, body: bytes) -> tuple[int, int, str, Any]:
    user = deps.require_user(rt, request)
    value, expires_in = rt.tickets.issue(user["id"])
    return 200, constants.CODE_OK, "ok", dto.ticket(value, expires_in)


async def connect(rt: Any, websocket: WebSocket) -> None:
    value = websocket.query_params.get("ticket") or ""
    if value == "":
        await websocket.close(code=4401)
        return
    try:
        user_id = await asyncio.to_thread(rt.tickets.consume, value)
    except Exception as exc:
        log.warning("ws ticket consume error: %s", exc)
        await websocket.close(code=4401)
        return
    if user_id is None:
        await websocket.close(code=4401)
        return
    try:
        user = await asyncio.to_thread(rt.store.get_user_by_id, user_id)
    except NotFound:
        await websocket.close(code=4401)
        return
    if user["status"] == constants.USER_DISABLED:
        await websocket.close(code=4403)
        return

    await websocket.accept()
    client = Client(websocket, user_id)
    hub = rt.hub
    hub.register(client)
    writer = asyncio.create_task(client.writer_loop())
    ping = asyncio.create_task(client.ping_loop())
    try:
        while True:
            message = await websocket.receive_text()
            await _handle_message(rt, client, message)
    except WebSocketDisconnect:
        pass
    except Exception as exc:
        log.info("ws connection closed: user=%s err=%s", user_id, exc)
    finally:
        writer.cancel()
        ping.cancel()
        hub.unregister(client)


async def _handle_message(rt: Any, client: Client, message: str) -> None:
    try:
        payload = json.loads(message)
    except ValueError:
        return
    if not isinstance(payload, dict):
        return
    message_type = payload.get("type")
    if message_type == "pong":
        return
    if message_type != "subscribe":
        return
    public_ids = payload.get("publicIds")
    if not isinstance(public_ids, list):
        return
    for public_id in public_ids[:100]:
        if not isinstance(public_id, str) or not PUBLIC_ID_PATTERN.match(public_id):
            continue
        try:
            owned = await asyncio.to_thread(
                rt.store.owns_submission, client.user_id, public_id
            )
        except Exception as exc:
            log.warning(
                "ws ownership check failed: user=%s public_id=%s err=%s",
                client.user_id,
                public_id,
                exc,
            )
            continue
        if owned:
            rt.hub.subscribe(client, public_id)
