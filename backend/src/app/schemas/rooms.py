from datetime import datetime
from typing import Literal
from pydantic import BaseModel


class RoomCreate(BaseModel):
    name: str
    type: Literal["public", "private", "dm"] = "public"


class RoomResponse(BaseModel):
    id: str
    name: str
    type: str
    created_by: str | None
    created_at: datetime

    model_config = {"from_attributes": True}


class RoomMemberResponse(BaseModel):
    user_id: str
    room_id: str
    role: str
    joined_at: datetime

    model_config = {"from_attributes": True}