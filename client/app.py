from textual.app import App
from client.ui.screens.chat import ChatScreen
from client.state.session import Session
from client.state.chat_state import ChatState
from client.constants import APP_CMD
from client.services.api_client import APIClient, AuthenticationError
from client.state.token_store import clear_tokens


class ChatApp(App):
	"""Minimal Textual application shell for the chat TUI.

	The app requires a pre-authenticated *session*. Authentication is
	handled exclusively via CLI commands (login / register).
	"""

	TITLE = APP_CMD.upper()

	def __init__(self, session: Session, default_room: str | None = None, **kwargs):
		super().__init__(**kwargs)
		self.session = session
		self.chat_state = ChatState()
		self.ws_client = None  # WebSocketClient, created after login
		self.default_room = default_room  # --room flag from CLI

	async def on_mount(self) -> None:  # type: ignore[override]
		# Validate token before pushing ChatScreen
		client = APIClient(token=self.session.access_token)
		try:
			me = await client.get_me()
			# Token valid — populate session and go to chat
			self.session.set_user(
				user_id=me.get("id", ""),
				username=me.get("username", ""),
				email=me.get("email", ""),
			)
			# Validate --room if provided
			if self.default_room:
				user_rooms = me.get("rooms", [])
				match = any(
					r.get("name") == self.default_room or r.get("id") == self.default_room
					for r in user_rooms
				)
				if not match:
					self.notify(
						f"Sala '{self.default_room}' não encontrada — abrindo sala padrão.",
						severity="warning",
						timeout=5,
					)
					self.default_room = None
			await self.push_screen(ChatScreen())
		except AuthenticationError:
			# Token expired/invalid — clear and exit
			self.session.clear()
			clear_tokens()
			self.exit(message=f"Sessão expirada. Faça login novamente: {APP_CMD} login -e EMAIL")
		except Exception:
			# Network error etc — still try ChatScreen, it will handle it
			await self.push_screen(ChatScreen())

	async def on_unmount(self) -> None:
		"""Clean up WS connections when the app exits."""
		if self.ws_client is not None:
			try:
				await self.ws_client.close()
			except Exception:
				pass
