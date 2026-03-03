import json
from fastapi import APIRouter, Depends, HTTPException, Query, Request, status
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy import select
from sqlalchemy.orm import selectinload

from app.core.config import settings
from app.core.deps import get_current_user, get_db
from app.models.models import Message, RoomMember, User
from app.schemas.messages import MessageCreate, MessageResponse

router = APIRouter()


@router.get("/{room_id}/messages", response_model=list[MessageResponse])
async def get_messages(
    room_id: str,
    search: str | None = Query(None, description="Search messages by content"),
    before: str | None = Query(None, description="Cursor: message ID to paginate before"),
    limit: int = Query(50, ge=1, le=100),
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    await _assert_member(db, room_id, current_user.id)

    q = select(Message).options(selectinload(Message.user)).where(Message.room_id == room_id)
    
    if search:
        search_pattern = f"%{search}%"
        q = q.where(Message.content.ilike(search_pattern))
    
    if before:
        pivot = await db.get(Message, before)
        if pivot:
            q = q.where(Message.created_at < pivot.created_at)
    
    q = q.order_by(Message.created_at.asc()).limit(limit)

    result = await db.execute(q)
    messages = result.scalars().all()
    
    # Adicionar username manualmente de cada mensagem
    for msg in messages:
        msg.username = msg.user.username if msg.user else None
    
    return messages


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
    
    # Adicionar username ao objeto
    msg.username = current_user.username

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


@router.patch("/{room_id}/messages/{message_id}", response_model=MessageResponse)
async def update_message(
    room_id: str,
    message_id: str,
    body: MessageCreate,
    request: Request,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Update a message (author only)."""
    await _assert_member(db, room_id, current_user.id)

    msg = await db.get(Message, message_id)
    if not msg:
        raise HTTPException(status_code=404, detail="Message not found")
    
    if msg.room_id != room_id:
        raise HTTPException(status_code=404, detail="Message not in this room")
    
    if msg.user_id != current_user.id:
        raise HTTPException(status_code=403, detail="Can only edit your own messages")
    
    if len(body.content.encode()) > settings.MAX_MESSAGE_SIZE_BYTES:
        raise HTTPException(status_code=413, detail="Message too large")
    
    msg.content = body.content
    await db.commit()
    await db.refresh(msg)
    
    # Adicionar username ao objeto
    msg.username = current_user.username
    
    # Broadcast update via Redis
    redis = request.app.state.redis
    payload = json.dumps({
        "type": "message_updated",
        "id": msg.id,
        "room_id": room_id,
        "content": msg.content,
        "updated_at": msg.updated_at.isoformat(),
    })
    await redis.publish(f"room:{room_id}", payload)
    
    return msg


@router.delete("/{room_id}/messages/{message_id}", status_code=status.HTTP_204_NO_CONTENT)
async def delete_message(
    room_id: str,
    message_id: str,
    request: Request,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Delete a message (author or room owner/admin)."""
    await _assert_member(db, room_id, current_user.id)

    msg = await db.get(Message, message_id)
    if not msg:
        raise HTTPException(status_code=404, detail="Message not found")
    
    if msg.room_id != room_id:
        raise HTTPException(status_code=404, detail="Message not in this room")
    
    # Check permissions: author or room owner/admin
    is_author = msg.user_id == current_user.id
    
    if not is_author:
        # Check if user is owner or admin of the room
        membership_result = await db.execute(
            select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == current_user.id)
        )
        membership = membership_result.scalar_one_or_none()
        if not membership or membership.role not in ("owner", "admin"):
            raise HTTPException(status_code=403, detail="Insufficient permissions")
    
    await db.delete(msg)
    await db.commit()
    
    # Broadcast deletion via Redis
    redis = request.app.state.redis
    payload = json.dumps({
        "type": "message_deleted",
        "id": msg.id,
        "room_id": room_id,
    })
    await redis.publish(f"room:{room_id}", payload)