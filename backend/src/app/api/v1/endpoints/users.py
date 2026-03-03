from fastapi import APIRouter, Depends, HTTPException, Query, status
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy import select, or_

from app.core.deps import get_current_user, get_db, get_admin_user
from app.core.security import hash_password, verify_password
from app.models.models import User
from app.schemas.users import (
    UserResponse,
    UserSearchResponse,
    UserUpdateRequest,
    PasswordUpdateRequest,
)

router = APIRouter()


@router.get("", response_model=list[UserSearchResponse])
async def search_users(
    search: str = Query(..., min_length=1, description="Search term for username"),
    limit: int = Query(20, ge=1, le=100),
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Search users by username."""
    search_pattern = f"%{search}%"
    result = await db.execute(
        select(User)
        .where(
            User.username.ilike(search_pattern),
            User.status == "active",
        )
        .order_by(User.username)
        .limit(limit)
    )
    return result.scalars().all()


@router.get("/{user_id}", response_model=UserResponse)
async def get_user(
    user_id: str,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Get user profile by ID."""
    user = await db.get(User, user_id)
    if not user:
        raise HTTPException(status_code=404, detail="User not found")
    return user


@router.patch("/me", response_model=UserResponse)
async def update_profile(
    body: UserUpdateRequest,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Update current user's profile."""
    if body.username:
        # Check if username is already taken
        result = await db.execute(
            select(User).where(
                User.username == body.username,
                User.id != current_user.id,
            )
        )
        if result.scalar_one_or_none():
            raise HTTPException(status_code=409, detail="Username already taken")
        current_user.username = body.username

    if body.email:
        # Check if email is already taken
        result = await db.execute(
            select(User).where(
                User.email == body.email,
                User.id != current_user.id,
            )
        )
        if result.scalar_one_or_none():
            raise HTTPException(status_code=409, detail="Email already taken")
        current_user.email = body.email

    await db.commit()
    await db.refresh(current_user)
    return current_user


@router.patch("/me/password", status_code=status.HTTP_204_NO_CONTENT)
async def update_password(
    body: PasswordUpdateRequest,
    db: AsyncSession = Depends(get_db),
    current_user: User = Depends(get_current_user),
):
    """Update current user's password."""
    if not verify_password(body.current_password, current_user.password_hash):
        raise HTTPException(status_code=401, detail="Invalid current password")

    current_user.password_hash = hash_password(body.new_password)
    await db.commit()


# Admin endpoints


@router.get("/admin/all", response_model=list[UserResponse])
async def list_all_users(
    limit: int = Query(100, ge=1, le=1000),
    db: AsyncSession = Depends(get_db),
    _: User = Depends(get_admin_user),
):
    """List all users (admin only)."""
    result = await db.execute(
        select(User)
        .order_by(User.created_at.desc())
        .limit(limit)
    )
    return result.scalars().all()


@router.patch("/{user_id}/deactivate", status_code=status.HTTP_204_NO_CONTENT)
async def deactivate_user(
    user_id: str,
    db: AsyncSession = Depends(get_db),
    _: User = Depends(get_admin_user),
):
    """Deactivate a user (admin only)."""
    user = await db.get(User, user_id)
    if not user:
        raise HTTPException(status_code=404, detail="User not found")
    
    user.status = "inactive"
    await db.commit()


@router.patch("/{user_id}/activate", status_code=status.HTTP_204_NO_CONTENT)
async def activate_user(
    user_id: str,
    db: AsyncSession = Depends(get_db),
    _: User = Depends(get_admin_user),
):
    """Activate a user (admin only)."""
    user = await db.get(User, user_id)
    if not user:
        raise HTTPException(status_code=404, detail="User not found")
    
    user.status = "active"
    await db.commit()
