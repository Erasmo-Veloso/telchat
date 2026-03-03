from textual.screen import Screen
from textual.widgets import Header, Footer, Static, Input
from textual.containers import Horizontal, Vertical
from client.ui.widgets.message_list import MessageList
from client.ui.widgets.sidebar import Sidebar, NewRoomRequested
from client.services.api_client import APIClient, APIError, AuthenticationError, NetworkError
from client.services.websocket_client import WebSocketClient
from client.models.message import Message
from client.ui.widgets.sidebar import RoomSelected
import uuid
import time

class ChatScreen(Screen):
    """Simple chat screen composed of header, message list and input."""

    CSS_PATH = "chat.tcss"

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

    async def _handle_auth_expired(self) -> None:
        """Clear session, close WS, and redirect to LoginScreen."""
        session = getattr(self.app, "session", None)
        if session is not None:
            session.clear()
        ws = getattr(self.app, "ws_client", None)
        if ws is not None:
            await ws.close()
            self.app.ws_client = None  # type: ignore[attr-defined]
        self._show_status("Sessão expirada — redirecionando para login…")
        from client.ui.screens.login import LoginScreen
        await self.app.switch_screen(LoginScreen())

    def compose(self):
        with Horizontal():
            yield Sidebar(id="sidebar")
            # Main column: header + room title, flexible message list, status, input and footer pinned
            with Vertical(id="main_col"):
                yield Header()
                yield Static("", id="room_title")
                # MessageList (no expand kwarg here for compatibility);
                # styles/flex will be applied at runtime in on_mount
                yield MessageList(id="messages")
                yield Static("", id="status")
                yield Input(placeholder="Escreva alguma coisa", id="input")
                yield Footer()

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
        me_data = None
        try:
            me_data = await client.get_me()
        except AuthenticationError:
            await self._handle_auth_expired()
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
                await self._handle_auth_expired()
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
                await self._handle_auth_expired()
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
                    messages.append(Message(
                        id=item.get("id"),
                        sender=self._resolve_sender(item),
                        content=item.get("content") or "",
                        timestamp=item.get("created_at"),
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
            ws = WebSocketClient(chat_state=state, token=token, session=session)
            self.app.ws_client = ws  # type: ignore[attr-defined]
            ws.subscribe_all()

        # Start a periodic timer to refresh UI with WS-received messages
        self.set_interval(2.0, self._poll_refresh, name="ws_poll")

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

    async def on_new_room_requested(self, message: "NewRoomRequested") -> None:  # type: ignore[name-defined]
        # Show CreateRoomScreen when Sidebar requests it
        from client.ui.screens.create_room import CreateRoomScreen

        await self.app.push_screen(CreateRoomScreen())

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
            messages = [Message(
                id=item.get("id"),
                sender=self._resolve_sender(item),
                content=item.get("content") or "",
                timestamp=item.get("created_at"),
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

        send_failed = False
        try:
            data = await client.send_message(room_id, content)
            # API returns the created message dict
            new_msg = Message(
                id=data.get("id", str(uuid.uuid4())),
                sender=self._resolve_sender(data),
                content=data.get("content", content),
                timestamp=data.get("created_at"),
            )
            self._show_status("")  # clear any previous error
        except AuthenticationError:
            await self._handle_auth_expired()
            return
        except NetworkError as exc:
            self._show_status(
                f"⚠ Falha ao enviar (rede): {exc} — mensagem mantida no campo",
                auto_clear=8,
            )
            send_failed = True
            new_msg = None
        except APIError as exc:
            self._show_status(
                f"✖ Falha ao enviar: {exc} — mensagem mantida no campo",
                auto_clear=8,
            )
            send_failed = True
            new_msg = None

        if send_failed:
            # Keep the message text in the input so the user can retry
            return

        # Append to state and refresh UI
        state.messages_by_room.setdefault(room_id, []).append(new_msg)

        try:
            messages_widget = self.query_one("#messages", MessageList)
            await messages_widget.refresh_view()
        except Exception:
            pass

        # Clear and refocus input
        try:
            input_widget = self.query_one("#input", Input)
            input_widget.value = ""
            await input_widget.focus()
        except Exception:
            pass

    async def _poll_refresh(self) -> None:
        """Periodic callback: refresh MessageList and Sidebar to reflect
        new messages received via WebSocket (state-only updates)."""
        try:
            messages_widget = self.query_one("#messages", MessageList)
            await messages_widget.refresh_view()
        except Exception:
            pass
        try:
            sidebar = self.query_one("#sidebar", Sidebar)
            await sidebar.refresh_view()
        except Exception:
            pass
