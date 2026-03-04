from textual.widget import Widget
from textual.widgets import Static, Input, Tree
from textual.containers import Vertical
from textual.message import Message
from textual.reactive import reactive
from rich.text import Text


class RoomSelected(Message):
    def __init__(self, sender, room: str) -> None:
        try:
            super().__init__()
        except TypeError:
            super().__init__()
        self.sender = sender
        self.room = room


# ── Category labels ──────────────────────────────────────────────────
_TYPE_LABELS = {
    "public": "Salas Públicas",
    "private": "Salas Privadas",
    "dm": "Mensagens Diretas",
}

_TYPE_ICONS = {
    "public": "#",
    "private": "🔒",
    "dm": "@",
}

_TYPE_ORDER = ["public", "private", "dm"]


class Sidebar(Widget):
    """Sidebar widget with tree-grouped rooms, unread badges and search.

    - Reads ``self.app.chat_state`` for room list, active room, unread markers
      and connection status.
    - Emits ``RoomSelected`` when a room is clicked.
    - Ctrl+F (handled by ChatScreen) focuses the search input.
    """

    show_border = False
    username = reactive("")

    def compose(self):
        yield Static("", id="user_info")
        yield Input(placeholder="Pesquisar sala…", id="room_search")
        yield Tree("Salas", id="room_tree")

    async def on_mount(self) -> None:  # type: ignore[override]
        # Hide search input by default (shown via Ctrl+F)
        try:
            self.query_one("#room_search", Input).display = False
        except Exception:
            pass
        await self.refresh_view()

    # ── Search handling ──────────────────────────────────────────────

    def show_search(self) -> None:
        """Show and focus the search input."""
        try:
            inp = self.query_one("#room_search", Input)
            inp.display = True
            inp.value = ""
            inp.focus()
        except Exception:
            pass

    def hide_search(self) -> None:
        """Hide search, clear filter and rebuild tree."""
        try:
            inp = self.query_one("#room_search", Input)
            inp.display = False
            inp.value = ""
        except Exception:
            pass

    async def on_input_changed(self, event: Input.Changed) -> None:
        """Filter rooms as the user types in the search box."""
        if event.input.id == "room_search":
            await self.refresh_view(filter_text=event.value.strip().lower())

    async def on_input_submitted(self, event: Input.Submitted) -> None:
        """Enter on search → select first visible room; Escape handled via key binding."""
        if event.input.id == "room_search":
            # select first matched room
            state = getattr(self.app, "chat_state", None)
            if state is None:
                return
            query = event.value.strip().lower()
            for room in state.rooms:
                name = room.get("name", "").lower()
                if not query or query in name:
                    self.post_message(RoomSelected(self, room["id"]))
                    self.hide_search()
                    await self.refresh_view()
                    return

    def on_key(self, event) -> None:
        """Escape closes search if open."""
        if event.key == "escape":
            try:
                inp = self.query_one("#room_search", Input)
                if inp.display:
                    self.hide_search()
                    self.call_later(self.refresh_view)
                    event.prevent_default()
                    event.stop()
            except Exception:
                pass

    # ── Tree rebuild ─────────────────────────────────────────────────

    async def refresh_view(self, filter_text: str = "") -> None:
        """Rebuild the tree from ``app.chat_state``."""
        state = getattr(self.app, "chat_state", None)
        user_info_w = self.query_one("#user_info", Static)

        if state is None:
            user_info_w.update("(sem estado)")
            return

        # User info + connection status
        session = getattr(self.app, "session", None)
        username = getattr(session, "username", None) or "guest"
        status = state.connection_status
        status_sym = {"connected": "●", "reconnecting": "○", "disconnected": "✖"}.get(status, "○")
        status_color = {"connected": "green", "reconnecting": "yellow", "disconnected": "red"}.get(status, "red")
        info = Text()
        info.append(f"  {username}\n", style="bold")
        info.append(f"  {status_sym} {status}", style=status_color)
        user_info_w.update(info)

        # Rebuild tree
        tree: Tree = self.query_one("#room_tree", Tree)
        tree.clear()
        tree.root.expand()

        # Group rooms by type
        grouped: dict[str, list[dict]] = {}
        for room in state.rooms:
            rtype = room.get("type", "public")
            if rtype not in grouped:
                grouped[rtype] = []
            grouped[rtype].append(room)

        for rtype in _TYPE_ORDER:
            rooms = grouped.get(rtype, [])
            if not rooms:
                continue

            category_label = _TYPE_LABELS.get(rtype, rtype.capitalize())
            branch = tree.root.add(category_label, expand=True)

            icon = _TYPE_ICONS.get(rtype, "#")

            for room in rooms:
                rid = room["id"]
                rname = room.get("name", rid)

                # Apply search filter
                if filter_text and filter_text not in rname.lower():
                    continue

                # Build label with unread badge
                label = Text()
                is_active = rid == state.active_room
                unread = rid in state.unread_rooms

                if is_active:
                    label.append(f" {icon} {rname} ", style="bold reverse")
                elif unread:
                    label.append(f" {icon} {rname}", style="bold yellow")
                    # Count unread messages (simple: count msgs after last read)
                    unread_count = self._count_unread(state, rid)
                    if unread_count > 0:
                        label.append(f" ({unread_count})", style="bold yellow")
                    else:
                        label.append(" •", style="bold yellow")
                else:
                    label.append(f" {icon} {rname}", style="")

                branch.add_leaf(label, data=rid)

        # Also add any unknown types
        for rtype, rooms in grouped.items():
            if rtype not in _TYPE_ORDER:
                branch = tree.root.add(rtype.capitalize(), expand=True)
                icon = "#"
                for room in rooms:
                    rid = room["id"]
                    rname = room.get("name", rid)
                    if filter_text and filter_text not in rname.lower():
                        continue
                    label = Text()
                    is_active = rid == state.active_room
                    unread = rid in state.unread_rooms
                    if is_active:
                        label.append(f" {icon} {rname} ", style="bold reverse")
                    elif unread:
                        label.append(f" {icon} {rname} •", style="bold yellow")
                    else:
                        label.append(f" {icon} {rname}", style="")
                    branch.add_leaf(label, data=rid)

    @staticmethod
    def _count_unread(state, room_id: str) -> int:
        """Rough unread count — counts messages in state for a room that
        arrived via WS (those not loaded from initial fetch don't carry a
        read marker, so this is best-effort)."""
        # For now we just return 0; the yellow dot is the primary indicator.
        # A proper implementation would need a 'last_read_index' per room.
        return 0

    # ── Tree node click → select room ────────────────────────────────

    async def on_tree_node_selected(self, event: Tree.NodeSelected) -> None:
        """When a leaf node with room data is clicked, select that room."""
        node = event.node
        room_id = node.data
        if room_id is None:
            return  # category branch, not a room leaf

        state = getattr(self.app, "chat_state", None)
        if state is not None:
            state.set_active_room(room_id)
        self.post_message(RoomSelected(self, room_id))
        await self.refresh_view()
