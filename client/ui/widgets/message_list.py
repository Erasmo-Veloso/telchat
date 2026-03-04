from textual.containers import VerticalScroll
from textual.widgets import Static
from rich.text import Text
from typing import List

from client.models.message import Message


# ── Compact timestamp helper ──────────────────────────────────────────
def _short_ts(raw: str | None) -> str:
    """Return HH:MM from an ISO timestamp, or empty string."""
    if not raw:
        return ""
    try:
        return raw.split("T")[1][:5]
    except Exception:
        return raw[:5] if len(raw) >= 5 else raw


class MessageList(VerticalScroll):
    """Scrollable message list that auto-scrolls to latest message.

    Use `await widget.refresh_view()` to rebuild the message list from
    `app.chat_state`. Each message becomes its own `Static` child so
    Textual handles real scrolling.
    """

    async def refresh_view(self) -> None:
        state = getattr(self.app, "chat_state", None)
        if state is None:
            await self.remove_children()
            await self.mount(Static("(sem estado)"))
            return

        room = state.active_room
        msgs: List[Message] = state.get_room_messages(room, limit=200, offset=0)

        await self.remove_children()

        if not msgs:
            await self.mount(Static("(sem mensagens)", classes="msg-empty"))
            return

        widgets: list[Static] = []
        last_sender: str | None = None

        for m in msgs[-200:]:
            ts = _short_ts(m.timestamp)

            if m.is_me:
                # ── My messages: green accent ──
                if last_sender != "__me__":
                    header = Text()
                    header.append("  Eu", style="bold green")
                    header.append(f"  {ts}", style="dim green")
                    widgets.append(Static(header, classes="msg-header-me"))
                    last_sender = "__me__"
                widgets.append(Static(
                    Text(f"    {m.content}", style="green"),
                    classes="msg-content-me",
                ))
            else:
                # ── Others: cyan sender, white content ──
                if last_sender != m.sender:
                    header = Text()
                    header.append(f"  {m.sender}", style="bold cyan")
                    header.append(f"  {ts}", style="dim")
                    widgets.append(Static(header, classes="msg-header"))
                    last_sender = m.sender
                widgets.append(Static(
                    Text(f"    {m.content}"),
                    classes="msg-content",
                ))

        await self.mount(*widgets)
        self.scroll_end(animate=False)
