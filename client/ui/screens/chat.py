from textual.screen import Screen
from textual.widgets import Header, Static, Input
from textual.containers import Horizontal, Vertical
from textual.message import Message as TMessage
from textual.binding import Binding
from client.ui.widgets.message_list import MessageList
from client.ui.widgets.sidebar import Sidebar, RoomSelected
from client.services.api_client import APIClient, APIError, AuthenticationError, NetworkError
from client.services.websocket_client import WebSocketClient
from client.constants import APP_CMD
from client.models.message import Message
import time


class WsMessageReceived(TMessage):
    """Posted by the WebSocket callback to trigger an instant UI refresh."""
    def __init__(self, room_id: str) -> None:
        super().__init__()
        self.room_id = room_id


class ChatScreen(Screen):
    """Simple chat screen composed of header, message list and input."""

    CSS_PATH = "chat.tcss"

    BINDINGS = [
        Binding("ctrl+q", "quit", "Sair", priority=True),
        Binding("escape", "focus_input", "Input", show=False),
        Binding("alt+up", "prev_room", "Sala ↑", show=False),
        Binding("alt+down", "next_room", "Sala ↓", show=False),
        Binding("ctrl+f", "search_rooms", "Pesquisar", show=False, priority=True),
    ]

    def action_focus_input(self) -> None:
        """Focus the message input field."""
        try:
            self.query_one("#input", Input).focus()
        except Exception:
            pass

    def _get_room_ids(self) -> list[str]:
        """Return ordered list of room ids from state."""
        state = getattr(self.app, "chat_state", None)
        if state is None:
            return []
        return [r["id"] for r in state.rooms]

    async def _switch_room_by_offset(self, offset: int) -> None:
        """Switch to room at *offset* (+1 next, -1 prev) from current."""
        state = getattr(self.app, "chat_state", None)
        if state is None:
            return
        ids = self._get_room_ids()
        if not ids:
            return
        try:
            idx = ids.index(state.active_room)
        except ValueError:
            idx = 0
        new_idx = (idx + offset) % len(ids)
        new_room = ids[new_idx]
        # Reuse the same logic as clicking a room in sidebar
        from client.ui.widgets.sidebar import RoomSelected
        state.set_active_room(new_room)
        self.post_message(RoomSelected(self, new_room))

    async def action_prev_room(self) -> None:
        await self._switch_room_by_offset(-1)

    async def action_next_room(self) -> None:
        await self._switch_room_by_offset(1)

    def action_search_rooms(self) -> None:
        """Toggle the room search input in the sidebar."""
        try:
            sidebar = self.query_one("#sidebar", Sidebar)
            sidebar.show_search()
        except Exception:
            pass

    def _update_footer_bar(self) -> None:
        """Rebuild the custom footer bar content."""
        session = getattr(self.app, "session", None)
        state = getattr(self.app, "chat_state", None)

        user = getattr(session, "username", "?") if session else "?"
        room = state.room_name(state.active_room) if state and state.active_room else "-"
        status = getattr(state, "connection_status", "offline") if state else "offline"

        status_icon = "\u2022" if status == "connected" else "\u25cb"  # ● or ○
        status_color = "green" if status == "connected" else "red"

        try:
            bar = self.query_one("#footer_bar", Static)
            from rich.text import Text
            t = Text()
            t.append("  \u2590 ", style="dim")
            t.append(f"{user}", style="bold")
            t.append("  \u2502  ", style="dim")
            t.append(f"# {room}", style="bold cyan")
            t.append("  \u2502  ", style="dim")
            t.append(f"{status_icon} {status}", style=status_color)
            t.append("  \u2502  ", style="dim")
            t.append("Ctrl+Q ", style="bold")
            t.append("Sair", style="dim")
            t.append("  Esc ", style="bold")
            t.append("Input", style="dim")
            t.append("  Alt+↑↓ ", style="bold")
            t.append("Sala", style="dim")
            t.append("  Ctrl+F ", style="bold")
            t.append("Pesquisar", style="dim")
            bar.update(t)
        except Exception:
            pass

    def _resolve_sender(self, item: dict) -> str:
        """Return a human-readable sender name for a message dict.

        If the message's user_id matches the current user, show our username.
        Otherwise prefer 'username' field, then fall back to truncated user_id.
        """
        uid = item.get("user_id", "")
        uname = item.get("username", "")
        session = getattr(self.app, "session", None)
        if session and uid and uid == getattr(session, "user_id", None):
            return session.username or uname or uid[:8]
        return uname or (uid[:8] if uid else "???")

    # ------------------------------------------------------------------
    # Helpers — status feedback & auth expiry
    # ------------------------------------------------------------------

    def _show_status(self, text: str, *, auto_clear: float = 0) -> None:
        """Update the #status widget. If *auto_clear* > 0 the message is
        removed after that many seconds."""
        try:
            w = self.query_one("#status", Static)
            w.update(text)
        except Exception:
            return
        if auto_clear > 0:
            self.set_timer(auto_clear, self._clear_status)

    def _clear_status(self) -> None:
        try:
            self.query_one("#status", Static).update("")
        except Exception:
            pass

    async def _try_refresh_token(self) -> bool:
        """Attempt to refresh the access token. Returns True on success."""
        session = getattr(self.app, "session", None)
        if session is None or not session.refresh_token:
            return False
        try:
            from client.services.api_client import APIClient
            from client.state.token_store import save_tokens
            client = APIClient()
            new = await client.refresh_tokens(session.refresh_token)
            at = new.get("access_token", "")
            rt = new.get("refresh_token", "")
            if at:
                session.set_tokens(at, rt or session.refresh_token)
                save_tokens(at, rt or "")
                return True
        except Exception:
            pass
        return False

    async def _handle_auth_expired(self) -> None:
        """Try to refresh token; if that fails, clear session and exit."""
        if await self._try_refresh_token():
            self._show_status("🔄 Token renovado.", auto_clear=3)
            return
        session = getattr(self.app, "session", None)
        if session is not None:
            session.clear()
        ws = getattr(self.app, "ws_client", None)
        if ws is not None:
            await ws.close()
            self.app.ws_client = None  # type: ignore[attr-defined]
        from client.state.token_store import clear_tokens
        clear_tokens()
        self.app.exit(message=f"Sessão expirada. Faz login novamente: {APP_CMD} login -e EMAIL")

    def compose(self):
        with Horizontal():
            yield Sidebar(id="sidebar")
            # Main column: header + room title, flexible message list, status, input and footer pinned
            with Vertical(id="main_col"):
                yield Header()
                yield Static("", id="room_title")
                yield MessageList(id="messages")
                yield Static("", id="status")
                yield Input(placeholder="Escreva alguma coisa", id="input")
                yield Static("", id="footer_bar")

    async def on_mount(self) -> None:  # type: ignore[override]
        # On entering the main screen, fetch user profile and rooms
        token = None
        session = getattr(self.app, "session", None)
        try:
            token = session.access_token
        except Exception:
            token = None
        client = APIClient(token=token)

        # --- Fetch /me to get user info + rooms ---
        # (If ChatApp already validated the token, session will have user data;
        #  we still call get_me to get the rooms list.)
        me_data = None
        try:
            me_data = await client.get_me()
        except AuthenticationError:
            # Token invalidated between ChatApp mount and ChatScreen mount;
            # clear tokens and show login on next app restart.
            if session is not None:
                session.clear()
            from client.state.token_store import clear_tokens
            clear_tokens()
            self._show_status("Sessão expirada — reinicie a aplicação para fazer login.")
            return
        except NetworkError as exc:
            self._show_status(f"⚠ Erro de rede: {exc}")
        except APIError as exc:
            self._show_status(f"Erro ao carregar perfil: {exc}")

        # Store user info in session
        if me_data and session is not None:
            session.set_user(
                user_id=me_data.get("id", ""),
                username=me_data.get("username", ""),
                email=me_data.get("email", ""),
            )

        # Use rooms from /me response (they include role, joined_at, etc.)
        rooms = None
        if me_data and "rooms" in me_data:
            rooms = []
            for r in me_data["rooms"]:
                rooms.append({
                    "id": r.get("id", ""),
                    "name": r.get("name", ""),
                    "type": r.get("type", "public"),
                })
        else:
            # Fallback: fetch rooms separately
            try:
                rooms = await client.get_rooms()
            except AuthenticationError:
                self._show_status("Sessão expirada — reinicie a aplicação.")
                return
            except NetworkError as exc:
                self._show_status(f"⚠ Erro de rede ao buscar salas: {exc}")
                rooms = None
            except APIError as exc:
                self._show_status(f"Erro ao buscar salas: {exc}")
                rooms = None

        if rooms:
            state = getattr(self.app, "chat_state", None)
            if state is not None:
                state.rooms = list(rooms)
                # auto-select first room if none active
                # If --room was passed via CLI, select that room
                default_room = getattr(self.app, "default_room", None)
                if default_room:
                    for r in rooms:
                        if r.get("name") == default_room or r.get("id") == default_room:
                            state.active_room = r["id"]
                            break
                if not state.active_room and rooms:
                    state.active_room = rooms[0]["id"]

        # load messages for active room
        state = getattr(self.app, "chat_state", None)
        active = getattr(state, "active_room", None) if state is not None else None
        if active:
            try:
                msgs = await client.get_room_messages(active, limit=50)
            except AuthenticationError:
                self._show_status("Sessão expirada — reinicie a aplicação.")
                return
            except NetworkError as exc:
                self._show_status(f"⚠ Erro de rede ao buscar mensagens: {exc}")
                msgs = None
            except APIError as exc:
                self._show_status(f"Erro ao buscar mensagens: {exc}")
                msgs = None

            if msgs and state is not None:
                # convert to Message models — API returns user_id / created_at
                messages = []
                for item in msgs:
                    uid = item.get("user_id", "")
                    is_mine = bool(session and uid and uid == getattr(session, "user_id", None))
                    messages.append(Message(
                        id=item.get("id"),
                        sender=self._resolve_sender(item),
                        content=item.get("content") or "",
                        timestamp=item.get("created_at"),
                        is_me=is_mine,
                    ))
                state.set_room_messages(active, messages)
        # refresh sidebar view if mounted
        try:
            sidebar = self.query_one("#sidebar", Sidebar)
            await sidebar.refresh_view()
        except Exception:
            pass

        # --- Start WebSocket client and subscribe to all rooms ---
        if token and state and state.rooms:
            def _ws_notify(room_id: str) -> None:
                """Called from the WS async task — post event to Textual."""
                try:
                    self.app.call_from_thread(
                        self.post_message, WsMessageReceived(room_id)
                    )
                except Exception:
                    pass

            ws = WebSocketClient(
                chat_state=state, token=token, session=session,
                on_message=_ws_notify,
            )
            self.app.ws_client = ws  # type: ignore[attr-defined]
            ws.subscribe_all()

        # update room title and message list
        try:
            title = self.query_one("#room_title", Static)
            if state is not None:
                title.update(f"# {state.room_name(state.active_room)}")
            messages_widget = self.query_one("#messages", MessageList)
            try:
                await messages_widget.refresh_view()
            except Exception:
                messages_widget.refresh()

            # focus input for quick typing
            try:
                self.query_one("#input", Input).focus()
            except Exception:
                pass
        except Exception:
            pass

        self._update_footer_bar()

    async def on_room_selected(self, message: "RoomSelected") -> None:  # type: ignore[name-defined]
        # Handler called when Sidebar emits RoomSelected (message.room is a room_id)
        room_id = message.room
        state = getattr(self.app, "chat_state", None)
        if state is not None:
            state.set_active_room(room_id)
        # fetch messages for newly selected room
        token = None
        try:
            token = getattr(self.app, "session", None).access_token
        except Exception:
            token = None
        client = APIClient(token=token)
        try:
            msgs = await client.get_room_messages(room_id, limit=50)
        except AuthenticationError:
            await self._handle_auth_expired()
            return
        except NetworkError as exc:
            self._show_status(f"⚠ Erro de rede: {exc}", auto_clear=5)
            msgs = None
        except APIError as exc:
            self._show_status(f"Erro ao buscar mensagens: {exc}", auto_clear=5)
            msgs = None

        if msgs and state is not None:
            session = getattr(self.app, "session", None)
            messages = [Message(
                id=item.get("id"),
                sender=self._resolve_sender(item),
                content=item.get("content") or "",
                timestamp=item.get("created_at"),
                is_me=bool(session and item.get("user_id") and item.get("user_id") == getattr(session, "user_id", None)),
            ) for item in msgs]
            state.set_room_messages(room_id, messages)

        # update UI widgets
        try:
            title = self.query_one("#room_title", Static)
            room_name = state.room_name(room_id) if state else room_id
            title.update(f"# {room_name}")
            messages_widget = self.query_one("#messages", MessageList)
            try:
                await messages_widget.refresh_view()
            except Exception:
                messages_widget.refresh()

            # focus input after switching room
            try:
                self.query_one("#input", Input).focus()
            except Exception:
                pass
        except Exception:
            pass

        self._update_footer_bar()

        # Subscribe WS to this room if not already
        ws = getattr(self.app, "ws_client", None)
        if ws is not None:
            ws.subscribe(room_id)
        # If for some reason we're not on ChatScreen, ensure navigation
        # (usually redundant because selection is inside this screen)
        # no-op: keep the user in this screen

    async def on_input_submitted(self, message: Input.Submitted) -> None:  # type: ignore[name-defined]
        """Handle Enter: send message to backend via API then update local state."""
        content = (message.value or "").strip()
        if not content:
            return

        state = getattr(self.app, "chat_state", None)
        if state is None:
            return

        room_id = getattr(state, "active_room", None)
        if not room_id:
            return

        # Send via API
        token = None
        try:
            token = getattr(self.app, "session", None).access_token
        except Exception:
            token = None
        client = APIClient(token=token)

        try:
            resp = await client.send_message(room_id, content)
            self._show_status("")  # clear any previous error
        except AuthenticationError:
            await self._handle_auth_expired()
            return
        except NetworkError as exc:
            self._show_status(
                f"⚠ Falha ao enviar (rede): {exc} — mensagem mantida no campo",
                auto_clear=8,
            )
            return
        except APIError as exc:
            self._show_status(
                f"Falha ao enviar: {exc} — mensagem mantida no campo",
                auto_clear=8,
            )
            return

        # Optimistic local append — WS dedup will skip when it arrives.
        session = getattr(self.app, "session", None)
        msg = Message(
            id=resp.get("id") if isinstance(resp, dict) else None,
            sender=session.username if session else "Eu",
            content=content,
            timestamp=resp.get("created_at") if isinstance(resp, dict) else None,
            is_me=True,
        )
        state.messages_by_room.setdefault(room_id, []).append(msg)

        # Refresh message list and clear input
        try:
            messages_widget = self.query_one("#messages", MessageList)
            await messages_widget.refresh_view()
        except Exception:
            pass

        try:
            input_widget = self.query_one("#input", Input)
            input_widget.value = ""
            await input_widget.focus()
        except Exception:
            pass

    async def on_ws_message_received(self, event: WsMessageReceived) -> None:
        """Instant UI refresh triggered by WebSocket callback."""
        try:
            messages_widget = self.query_one("#messages", MessageList)
            await messages_widget.refresh_view()
        except Exception:
            pass
        # Refresh sidebar to show unread badges
        try:
            sidebar = self.query_one("#sidebar", Sidebar)
            await sidebar.refresh_view()
        except Exception:
            pass
