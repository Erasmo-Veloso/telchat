from textual.widget import Widget
from textual.widgets import Static, Button
from textual.containers import Vertical, Horizontal
from textual.message import Message
from textual.reactive import reactive
from rich.text import Text


class RoomSelected(Message):
    def __init__(self, sender, room: str) -> None:
        # Message base may not accept sender in constructor depending on
        # Textual version; store sender explicitly and keep Message init
        # parameterless.
        try:
            super().__init__()
        except TypeError:
            # older/newer Textual variations
            super().__init__()
        self.sender = sender
        self.room = room


class NewRoomRequested(Message):
    def __init__(self, sender) -> None:
        try:
            super().__init__()
        except TypeError:
            super().__init__()
        self.sender = sender


class Sidebar(Widget):
    """Sidebar widget showing user info, rooms and new-room action.

    - Does not call any API directly.
    - Reads `self.app.chat_state` for room list, active room, unread markers
      and connection status.
    - Emits `RoomSelected` and `NewRoomRequested` messages when actions
      are triggered.
    """

    show_border = False
    username = reactive("")

    def compose(self):
        yield Static("", id="user_info")
        yield Button("[+] New Room", id="new_room")
        yield Static("", id="rooms_label")
        with Vertical(id="rooms"):
            # room buttons will be mounted dynamically on mount/refresh
            pass

    async def on_mount(self) -> None:  # type: ignore[override]
        await self.refresh_view()

    async def refresh_view(self) -> None:
        """Rebuild the rooms list from `app.chat_state`."""
        state = getattr(self.app, "chat_state", None)
        user_info = self.query_one("#user_info", Static)
        rooms_container = self.query_one("#rooms", Vertical)

        if state is None:
            user_info.update("(no state)")
            return

        # user info and connection status
        session = getattr(self.app, "session", None)
        username = getattr(session, "username", None) or "guest"
        status = state.connection_status
        status_symbol = {"connected": "●", "reconnecting": "○", "disconnected": "✖"}.get(status, "○")
        user_info.update(Text(f"{username}\n{status_symbol} {status}"))

        # clear existing room buttons
        for child in list(rooms_container.children):
            await child.remove()

        # create room buttons  — rooms are dicts {id, name, type}
        for room in state.rooms:
            rid = room["id"]
            rname = room.get("name", rid)
            label = f"# {rname}"
            if rid in state.unread_rooms:
                label = f"{label}  •"

            btn = Button(label, id=f"room-{rid}")
            # highlight active room via style/variant
            if rid == state.active_room:
                btn.variant = "primary"
            await rooms_container.mount(btn)

    async def on_button_pressed(self, event) -> None:  # type: ignore[override]
        bid = getattr(event.button, "id", "")
        if bid == "new_room":
            # post_message is synchronous; do not await it
            self.post_message(NewRoomRequested(self))
            return

        if bid.startswith("room-"):
            room_id = bid[len("room-"):]
            # update chat_state active room (Sidebar doesn't call API)
            state = getattr(self.app, "chat_state", None)
            if state is not None:
                state.set_active_room(room_id)
            # post_message is synchronous; do not await it
            self.post_message(RoomSelected(self, room_id))
            # refresh own view to update highlights
            await self.refresh_view()
