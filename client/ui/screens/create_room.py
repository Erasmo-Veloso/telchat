from textual.screen import Screen
from textual.widgets import Input, Button, Static
from textual.containers import Vertical, Horizontal

from client.services.api_client import APIClient, APIError, AuthenticationError, NetworkError
from client.ui.screens.chat import ChatScreen
from client.ui.widgets.sidebar import RoomSelected


class CreateRoomScreen(Screen):
    """Screen to create a new chat room.

    This screen performs the network call to create a room, then updates
    `app.chat_state`, sets the new room active and navigates to `ChatScreen`.
    """

    def compose(self):
        yield Static("\nCreate a new room\n", id="title")
        with Vertical(id="form"):
            yield Input(placeholder="Room name", id="room_name")
            # simple visibility selector: two buttons toggling selection
            with Horizontal(id="visibility"):
                yield Button("Public", id="vis_public", variant="primary")
                yield Button("Private", id="vis_private", variant="default")
            with Horizontal(id="actions"):
                yield Button("Create", id="create", variant="primary")
                yield Button("Cancel", id="cancel", variant="default")
            yield Static("", id="status")

    async def on_button_pressed(self, event) -> None:  # type: ignore[override]
        bid = getattr(event.button, "id", None)
        status = self.query_one("#status", Static)

        # visibility toggle
        if bid in ("vis_public", "vis_private"):
            # update button variants to reflect selection
            public_btn = self.query_one("#vis_public", Button)
            private_btn = self.query_one("#vis_private", Button)
            if bid == "vis_public":
                public_btn.variant = "primary"
                private_btn.variant = "default"
            else:
                public_btn.variant = "default"
                private_btn.variant = "primary"
            return

        if bid == "cancel":
            await self.app.pop_screen()
            return

        if bid != "create":
            return

        name = (self.query_one("#room_name", Input).value or "").strip()
        if not name:
            status.update("Room name cannot be empty")
            return

        vis = "public" if self.query_one("#vis_public", Button).variant == "primary" else "private"

        status.update("Creating room...")
        token = None
        try:
            token = getattr(self.app, "session", None).access_token
        except Exception:
            token = None
        client = APIClient(token=token)
        try:
            room = await client.create_room(name, room_type=vis)
        except AuthenticationError:
            status.update("Sessão expirada — faça login novamente")
            session = getattr(self.app, "session", None)
            if session:
                session.clear()
            from client.ui.screens.login import LoginScreen
            await self.app.switch_screen(LoginScreen())
            return
        except NetworkError as exc:
            status.update(f"⚠ Erro de rede: {exc}")
            return
        except APIError as exc:
            status.update(f"Failed to create room: {exc}")
            return

        # update state
        state = getattr(self.app, "chat_state", None)
        if state is not None:
            # room is a dict from the API: {id, name, type, ...}
            room_dict = {
                "id": room.get("id", "") if isinstance(room, dict) else str(room),
                "name": room.get("name", name) if isinstance(room, dict) else name,
                "type": room.get("type", vis) if isinstance(room, dict) else vis,
            }
            state.add_room(room_dict)
            state.set_active_room(room_dict["id"])

        room_id = room_dict["id"] if state is not None else ""

        # close create screen
        await self.app.pop_screen()

        # refresh sidebar (if present) and notify ChatScreen about the new room
        try:
            sidebar = self.app.query_one("#sidebar")
            await sidebar.refresh_view()
        except Exception:
            pass

        # post RoomSelected message so ChatScreen will load messages for the new room
        try:
            self.app.post_message(RoomSelected(self, room_id))
        except Exception:
            pass
