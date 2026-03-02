import json
import structlog
from fastapi import APIRouter, WebSocket, WebSocketDisconnect, status
from sqlalchemy import select

from app.core.security import decode_access_token
from app.db.session import AsyncSessionLocal
from app.models.models import User, RoomMember

ws_router = APIRouter()
log = structlog.get_logger()


@ws_router.websocket("/ws/rooms/{room_id}")
async def websocket_room(websocket: WebSocket, room_id: str):
    # --- Auth on handshake ---
    token = websocket.query_params.get("token")
    if not token:
        await websocket.close(code=status.WS_1008_POLICY_VIOLATION)
        return

    user_id = decode_access_token(token)
    if not user_id:
        await websocket.close(code=status.WS_1008_POLICY_VIOLATION)
        return

    async with AsyncSessionLocal() as db:
        result = await db.execute(
            select(RoomMember).where(
                RoomMember.user_id == user_id,
                RoomMember.room_id == room_id,
            )
        )
        if not result.scalar_one_or_none():
            await websocket.close(code=status.WS_1008_POLICY_VIOLATION)
            return

        user_result = await db.execute(select(User).where(User.id == user_id))
        user = user_result.scalar_one_or_none()

    await websocket.accept()
    log.info("ws.connected", user_id=user_id, room_id=room_id)

    redis = websocket.app.state.redis
    pubsub = redis.pubsub()
    await pubsub.subscribe(f"room:{room_id}")

    try:
        async for raw in pubsub.listen():
            if raw["type"] != "message":
                continue
            data = raw["data"]
            # Forward to WebSocket client
            await websocket.send_text(data)
    except WebSocketDisconnect:
        log.info("ws.disconnected", user_id=user_id, room_id=room_id)
    finally:
        await pubsub.unsubscribe(f"room:{room_id}")
        await pubsub.aclose()