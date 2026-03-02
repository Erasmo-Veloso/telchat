import json
from fastapi import APIRouter, Depends, HTTPException, Query, Request, status
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy import select

from app.core.config import settings
from app.core.deps import get_current_user, get_db
from app.models.models import Message, RoomMember, User
from app.schemas.messages import MessageCreate, MessageResponse

router = APIRouter()


@router.get("/{room_id}/messages", response_model=list[MessageResponse])
async def get_messages(
    room_id: str,
    before: str | None = Query(None, description="Cursor: message ID to paginate before"),
    limit: int = Query(50, ge=1, le=100),
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    await _assert_member(db, room_id, current_user.id)

    q = select(Message).where(Message.room_id == room_id)
    if before:
        pivot = await db.get(Message, before)
        if pivot:
            q = q.where(Message.created_at < pivot.created_at)
    q = q.order_by(Message.created_at.desc()).limit(limit)

    result = await db.execute(q)
    return result.scalars().all()


@router.post("/{room_id}/messages", response_model=MessageResponse, status_code=status.HTTP_201_CREATED)
async def post_message(
    room_id: str,
    body: MessageCreate,
    request: Request,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    await _assert_member(db, room_id, current_user.id)

    if len(body.content.encode()) > settings.MAX_MESSAGE_SIZE_BYTES:
        raise HTTPException(status_code=413, detail="Message too large")

    msg = Message(room_id=room_id, user_id=current_user.id, content=body.content)
    db.add(msg)
    await db.commit()
    await db.refresh(msg)

    # Broadcast via Redis Pub/Sub
    redis = request.app.state.redis
    payload = json.dumps({
        "id": msg.id,
        "room_id": room_id,
        "user_id": current_user.id,
        "username": current_user.username,
        "content": msg.content,
        "created_at": msg.created_at.isoformat(),
    })
    await redis.publish(f"room:{room_id}", payload)

    return msg


async def _assert_member(db: AsyncSession, room_id: str, user_id: str):
    result = await db.execute(
        select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == user_id)
    )
    if not result.scalar_one_or_none():
        raise HTTPException(status_code=403, detail="Not a member of this room")