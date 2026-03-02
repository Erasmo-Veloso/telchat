from textual.screen import Screen
from textual.widgets import Input, Button, Static
from textual.containers import Vertical, Horizontal


class RegisterScreen(Screen):
    """Simple registration screen UI scaffold.

    Registration network logic is intentionally not implemented yet; this
    screen provides the UI and will call a service later.
    """

    def compose(self):
        yield Static("\nCreate an account\n", id="title")
        with Vertical(id="form"):
            yield Input(placeholder="Username", id="username")
            yield Input(placeholder="Email", id="email")
            yield Input(placeholder="Password", password=True, id="password")
            yield Input(placeholder="Confirm password", password=True, id="confirm")
            with Horizontal(id="actions"):
                yield Button("Register", id="submit", variant="primary")
                yield Button("Back to Login", id="back", variant="default")
            yield Static("", id="status")

    async def on_button_pressed(self, event) -> None:  # type: ignore[override]
        bid = getattr(event.button, "id", None)
        status = self.query_one("#status", Static)

        if bid == "back":
            await self.app.pop_screen()
            return

        if bid != "submit":
            return

        username = (self.query_one("#username", Input).value or "").strip()
        email = (self.query_one("#email", Input).value or "").strip()
        password = self.query_one("#password", Input).value or ""
        confirm = self.query_one("#confirm", Input).value or ""

        if not username or not email or not password:
            status.update("Fill all fields")
            return

        if password != confirm:
            status.update("Passwords do not match")
            return

        # Registration not implemented yet; show placeholder message
        status.update("Registration is not implemented yet.")
