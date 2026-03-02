from textual.widget import Widget
from rich.panel import Panel
from rich.text import Text
from typing import List

from client.models.message import Message


class MessageList(Widget):
    """Message list widget that updates from `app.chat_state`.

    Use `await widget.refresh_view()` to pull latest messages from state
    and update the displayed content. This avoids depending on a
    ScrollView implementation which varies across Textual versions.
    """

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self._text = ""

    async def refresh_view(self) -> None:
        state = getattr(self.app, "chat_state", None)
        if state is None:
            self._text = "(no state)"
            self.refresh()
            return

        room = state.active_room
        msgs: List[Message] = state.get_room_messages(room, limit=200, offset=0)

        if not msgs:
            self._text = "(no messages)"
            self.refresh()
            return

        lines = []
        for m in msgs:
            ts = f"[{m.timestamp}] " if m.timestamp else ""
            lines.append(f"{ts}{m.sender}: {m.content}")

        self._text = "\n".join(lines[-200:])
        self.refresh()

    def render(self):
        # Add a small title so the panel is visible even when empty
        return Panel(Text(self._text or "(no messages)"), title="Messages")
