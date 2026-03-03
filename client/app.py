from textual.app import App
from client.ui.screens.chat import ChatScreen
from client.ui.screens.login import LoginScreen
from client.state.session import Session
from client.state.chat_state import ChatState


class ChatApp(App):
	"""Minimal Textual application shell for the chat TUI.

	The app owns a `Session` instance which is shared with screens via
	`self.session`.

	If a pre-authenticated *session* is supplied (from CLI login), the app
	skips LoginScreen and goes straight to ChatScreen.
	"""

	TITLE = "Chat TUI"

	def __init__(self, session: Session | None = None, default_room: str | None = None, **kwargs):
		super().__init__(**kwargs)
		self.session = session if session is not None else Session()
		self.chat_state = ChatState()
		self.ws_client = None  # WebSocketClient, created after login
		self.default_room = default_room  # --room flag from CLI

	async def on_mount(self) -> None:  # type: ignore[override]
		if self.session.is_authenticated():
			await self.push_screen(ChatScreen())
		else:
			await self.push_screen(LoginScreen())

	async def on_unmount(self) -> None:
		"""Clean up WS connections when the app exits."""
		if self.ws_client is not None:
			try:
				await self.ws_client.close()
			except Exception:
				pass
