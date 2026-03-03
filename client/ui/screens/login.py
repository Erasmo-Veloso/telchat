from textual.screen import Screen
from textual.widgets import Input, Button, Static
from textual.reactive import reactive
from textual.containers import Vertical, Horizontal

from client.services.api_client import APIClient, APIError, NetworkError
from client.ui.screens.chat import ChatScreen
from client.ui.screens.register import RegisterScreen
from client.state.token_store import save_tokens


class LoginScreen(Screen):
    """Improved Login screen layout.

    UI-only: network calls remain in `APIClient`.
    """

    email = reactive("")
    password = reactive("")

    def compose(self):
        yield Static("\nWelcome back\n", id="title")
        with Vertical(id="form"):
            yield Input(placeholder="Email", id="email")
            yield Input(placeholder="Password", password=True, id="password")
            with Horizontal(id="actions"):
                yield Button("Login", id="submit", variant="primary")
                yield Button("Register", id="register", variant="default")
            yield Static("", id="status")

    async def on_button_pressed(self, event) -> None:  # type: ignore[override]
        bid = getattr(event.button, "id", None)
        status = self.query_one("#status", Static)

        if bid == "register":
            await self.app.push_screen(RegisterScreen())
            return

        if bid != "submit":
            return

        email_widget = self.query_one("#email", Input)
        password_widget = self.query_one("#password", Input)

        email = (email_widget.value or "").strip()
        password = password_widget.value or ""

        if not email or not password:
            status.update("Provide email and password")
            return

        status.update("Logging in...")
        client = APIClient()
        try:
            tokens = await client.login(email, password)
        except NetworkError as exc:
            status.update(f"⚠ Erro de rede: {exc}")
            return
        except APIError as exc:
            status.update(f"Login failed: {exc}")
            return

        session = getattr(self.app, "session", None)
        if session is None:
            status.update("Internal error: no session available")
            return

        session.set_tokens(tokens.get("access_token"), tokens.get("refresh_token"))
        # Persist tokens so CLI commands work without re-login
        if tokens.get("access_token") and tokens.get("refresh_token"):
            save_tokens(tokens["access_token"], tokens["refresh_token"])
        status.update("Login successful")

        await self.app.push_screen(ChatScreen())
