from dataclasses import dataclass
from typing import Optional


@dataclass
class Message:
    """Client-side message model."""

    id: Optional[str]
    sender: str
    content: str
    timestamp: Optional[str] = None
    is_me: bool = False
