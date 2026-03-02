from typing import List, Set, Dict
from client.models.message import Message


class ChatState:
    """In-memory chat state. UI will observe this state.

    Rooms are stored as dicts: {"id": "<uuid>", "name": "<name>", "type": "public"|"private"}.
    active_room is the room **id** (UUID string).
    messages_by_room is keyed by room id.
    """

    def __init__(self) -> None:
        # messages per room (keyed by room id)
        self.messages_by_room: Dict[str, List[Message]] = {}

        # rooms available to the user — list of dicts {id, name, type}
        self.rooms: List[Dict] = []

        # active room id (UUID)
        self.active_room: str = ""

        # set of room ids that have unread messages
        self.unread_rooms: Set[str] = set()

        # connection status: 'connected' | 'reconnecting' | 'disconnected'
        self.connection_status: str = "connected"

    # --- helpers ---

    def room_ids(self) -> List[str]:
        return [r["id"] for r in self.rooms]

    def room_name(self, room_id: str) -> str:
        """Return the display name for a room id."""
        for r in self.rooms:
            if r["id"] == room_id:
                return r.get("name", room_id)
        return room_id

    def room_by_name(self, name: str) -> Dict | None:
        for r in self.rooms:
            if r.get("name") == name:
                return r
        return None

    # --- messages ---

    def add_message(self, room_id: str, message: Message) -> None:
        self.messages_by_room.setdefault(room_id, []).append(message)

    def set_room_messages(self, room_id: str, messages: List[Message]) -> None:
        self.messages_by_room[room_id] = list(messages)

    def get_room_messages(self, room_id: str, limit: int = 50, offset: int = 0) -> List[Message]:
        msgs = self.messages_by_room.get(room_id, [])
        return msgs[offset : offset + limit]

    # --- room helpers ---

    def set_active_room(self, room_id: str) -> None:
        if room_id in self.room_ids():
            self.active_room = room_id
            self.unread_rooms.discard(room_id)

    def mark_unread(self, room_id: str) -> None:
        if room_id in self.room_ids() and room_id != self.active_room:
            self.unread_rooms.add(room_id)

    def add_room(self, room: Dict) -> None:
        """Add a room dict {id, name, type}. Ignores duplicates by id."""
        if room["id"] not in self.room_ids():
            self.rooms.append(room)
