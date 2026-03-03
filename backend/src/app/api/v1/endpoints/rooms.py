from fastapi import APIRouter, Depends, HTTPException, Query, status
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy import select

from app.core.deps import get_current_user, get_db
from app.models.models import Room, RoomMember, User, RoomBan
from app.schemas.rooms import RoomCreate, RoomResponse, RoomMemberResponse

router = APIRouter()


@router.post("", response_model=RoomResponse, status_code=status.HTTP_201_CREATED)
async def create_room(
    body: RoomCreate,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    room = Room(name=body.name, type=body.type, created_by=current_user.id)
    db.add(room)
    await db.flush()

    membership = RoomMember(user_id=current_user.id, room_id=room.id, role="owner")
    db.add(membership)
    await db.commit()
    await db.refresh(room)
    return room


@router.get("", response_model=list[RoomResponse])
async def list_rooms(
    search: str | None = Query(None, description="Search rooms by name"),
    limit: int = Query(100, ge=1, le=1000),
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    query = (
        select(Room)
        .join(RoomMember, Room.id == RoomMember.room_id)
        .where(RoomMember.user_id == current_user.id)
    )
    
    if search:
        search_pattern = f"%{search}%"
        query = query.where(Room.name.ilike(search_pattern))
    
    query = query.order_by(Room.created_at.desc()).limit(limit)
    result = await db.execute(query)
    return result.scalars().all()


@router.get("/{room_id}", response_model=RoomResponse)
async def get_room(
    room_id: str,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    room = await _get_room_or_403(db, room_id, current_user.id)
    return room


@router.post("/{room_id}/members/{user_id}", response_model=RoomMemberResponse, status_code=201)
async def add_member(
    room_id: str,
    user_id: str,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    room = await _get_room_or_403(db, room_id, current_user.id)

    # Only owners/admins can add members
    membership_result = await db.execute(
        select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == current_user.id)
    )
    membership = membership_result.scalar_one_or_none()
    if not membership or membership.role not in ("owner", "admin"):
        raise HTTPException(status_code=403, detail="Insufficient permissions")

    target_user = await db.get(User, user_id)
    if not target_user:
        raise HTTPException(status_code=404, detail="User not found")

    existing = await db.execute(
        select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == user_id)
    )
    if existing.scalar_one_or_none():
        raise HTTPException(status_code=409, detail="User already a member")

    new_member = RoomMember(user_id=user_id, room_id=room_id, role="member")
    db.add(new_member)
    await db.commit()
    await db.refresh(new_member)
    return new_member


@router.delete("/{room_id}/members/{user_id}", status_code=status.HTTP_204_NO_CONTENT)
async def remove_member(
    room_id: str,
    user_id: str,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    await _get_room_or_403(db, room_id, current_user.id)

    # Can leave themselves, or owners/admins can remove others
    if user_id != current_user.id:
        membership_result = await db.execute(
            select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == current_user.id)
        )
        caller_membership = membership_result.scalar_one_or_none()
        if not caller_membership or caller_membership.role not in ("owner", "admin"):
            raise HTTPException(status_code=403, detail="Insufficient permissions")

    target = await db.execute(
        select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == user_id)
    )
    rm = target.scalar_one_or_none()
    if not rm:
        raise HTTPException(status_code=404, detail="Member not found")

    await db.delete(rm)
    await db.commit()


async def _get_room_or_403(db: AsyncSession, room_id: str, user_id: str) -> Room:
    result = await db.execute(
        select(Room)
        .join(RoomMember, Room.id == RoomMember.room_id)
        .where(Room.id == room_id, RoomMember.user_id == user_id)
    )
    room = result.scalar_one_or_none()
    if not room:
        raise HTTPException(status_code=403, detail="Room not found or access denied")
    return room


@router.delete("/{room_id}", status_code=status.HTTP_204_NO_CONTENT)
async def delete_room(
    room_id: str,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Delete a room (owner only)."""
    room = await _get_room_or_403(db, room_id, current_user.id)
    
    # Only owner can delete
    membership_result = await db.execute(
        select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == current_user.id)
    )
    membership = membership_result.scalar_one_or_none()
    if not membership or membership.role != "owner":
        raise HTTPException(status_code=403, detail="Only room owner can delete")
    
    await db.delete(room)
    await db.commit()


@router.get("/{room_id}/members", response_model=list[RoomMemberResponse])
async def get_room_members(
    room_id: str,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Get all members of a room."""
    await _get_room_or_403(db, room_id, current_user.id)
    
    result = await db.execute(
        select(RoomMember)
        .where(RoomMember.room_id == room_id)
        .order_by(RoomMember.joined_at.asc())
    )
    return result.scalars().all()


@router.post("/{room_id}/members/{user_id}/ban", status_code=status.HTTP_204_NO_CONTENT)
async def ban_member(
    room_id: str,
    user_id: str,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Ban a user from a room (owner/admin only)."""
    room = await _get_room_or_403(db, room_id, current_user.id)
    
    # Check permissions
    membership_result = await db.execute(
        select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == current_user.id)
    )
    membership = membership_result.scalar_one_or_none()
    if not membership or membership.role not in ("owner", "admin"):
        raise HTTPException(status_code=403, detail="Insufficient permissions")
    
    # Check if user exists
    target_user = await db.get(User, user_id)
    if not target_user:
        raise HTTPException(status_code=404, detail="User not found")
    
    # Check if already banned
    existing_ban = await db.execute(
        select(RoomBan).where(RoomBan.room_id == room_id, RoomBan.user_id == user_id)
    )
    if existing_ban.scalar_one_or_none():
        raise HTTPException(status_code=409, detail="User already banned from this room")
    
    # Remove member if they are a member
    member_to_remove = await db.execute(
        select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == user_id)
    )
    rm = member_to_remove.scalar_one_or_none()
    if rm:
        await db.delete(rm)
    
    # Add ban
    ban = RoomBan(user_id=user_id, room_id=room_id, banned_by=current_user.id)
    db.add(ban)
    await db.commit()


@router.delete("/{room_id}/members/{user_id}/ban", status_code=status.HTTP_204_NO_CONTENT)
async def unban_member(
    room_id: str,
    user_id: str,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Unban a user from a room (owner/admin only)."""
    room = await _get_room_or_403(db, room_id, current_user.id)
    
    # Check permissions
    membership_result = await db.execute(
        select(RoomMember).where(RoomMember.room_id == room_id, RoomMember.user_id == current_user.id)
    )
    membership = membership_result.scalar_one_or_none()
    if not membership or membership.role not in ("owner", "admin"):
        raise HTTPException(status_code=403, detail="Insufficient permissions")
    
    # Find and delete ban
    ban_result = await db.execute(
        select(RoomBan).where(RoomBan.room_id == room_id, RoomBan.user_id == user_id)
    )
    ban = ban_result.scalar_one_or_none()
    if not ban:
        raise HTTPException(status_code=404, detail="User is not banned from this room")
    
    await db.delete(ban)
    await db.commit()