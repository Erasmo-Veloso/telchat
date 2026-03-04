"""WebSocket client with auto-reconnect for the chat TUI.

Responsibilities:
- Connect to ``ws://<host>/ws/rooms/{room_id}?token=<JWT>`` per room.
- Run as a background ``asyncio.Task`` (one per room).
- Parse incoming JSON messages and update ``chat_state`` (never touches UI).
- Reconnect automatically on disconnect with exponential back-off.
- Keep ``chat_state.connection_status`` in sync.

Usage from ChatApp / ChatScreen:
    ws = WebSocketClient(chat_state=app.chat_state, token=app.session.access_token)
    ws.subscribe(room_id)      # starts a background listener for that room
    ws.unsubscribe(room_id)    # stops it
    await ws.close()           # tears down all connections
"""

from __future__ import annotations

import asyncio
import json
import logging
from typing import Callable, Dict, Optional

try:
    from websockets.asyncio.client import connect as ws_connect
except ImportError:
    # Fallback: older websockets (<14) used websockets.connect directly
    import websockets  # type: ignore[import-untyped]
    ws_connect = websockets.connect  # type: ignore[attr-defined]

from client.models.message import Message

log = logging.getLogger(__name__)


class WebSocketClient:
    """Manages one WebSocket connection per subscribed room."""

    # Reconnect tunables
    INITIAL_BACKOFF: float = 1.0
    MAX_BACKOFF: float = 30.0
    BACKOFF_FACTOR: float = 2.0

    def __init__(
        self,
        chat_state,
        token: str,
        base_url: str | None = None,
        session=None,
        on_message: Optional[Callable[[str], None]] = None,
    ) -> None:
        self._state = chat_state
        self._token = token
        import os
        if base_url is None:
            server = os.environ.get("CHAT_SERVER_URL", "http://localhost:8000")
            # Convert http(s) to ws(s)
            base_url = server.replace("https://", "wss://").replace("http://", "ws://")
        self._base_url = base_url.rstrip("/")
        self._session = session  # Session object for resolving usernames
        self._on_message = on_message  # callback invoked after each new msg

        # room_id -> running Task
        self._tasks: Dict[str, asyncio.Task] = {}
        # room_id -> Event used to signal "please stop"
        self._stop_events: Dict[str, asyncio.Event] = {}

    # ------------------------------------------------------------------
    # Public API
    # ------------------------------------------------------------------

    def subscribe(self, room_id: str) -> None:
        """Start listening on *room_id* in the background."""
        if room_id in self._tasks and not self._tasks[room_id].done():
            return  # already subscribed
        stop = asyncio.Event()
        self._stop_events[room_id] = stop
        self._tasks[room_id] = asyncio.create_task(
            self._listen_loop(room_id, stop),
            name=f"ws-{room_id[:8]}",
        )

    def unsubscribe(self, room_id: str) -> None:
        """Stop listening on *room_id*."""
        stop = self._stop_events.pop(room_id, None)
        if stop is not None:
            stop.set()
        task = self._tasks.pop(room_id, None)
        if task is not None and not task.done():
            task.cancel()

    async def close(self) -> None:
        """Tear down all connections."""
        for rid in list(self._tasks):
            self.unsubscribe(rid)
        # Give tasks a moment to finish
        tasks = [t for t in self._tasks.values() if not t.done()]
        if tasks:
            await asyncio.gather(*tasks, return_exceptions=True)
        self._tasks.clear()
        self._stop_events.clear()
        self._state.connection_status = "disconnected"

    def subscribe_all(self) -> None:
        """Subscribe to every room currently in chat_state."""
        for room in self._state.rooms:
            rid = room["id"] if isinstance(room, dict) else str(room)
            self.subscribe(rid)

    # ------------------------------------------------------------------
    # Internal
    # ------------------------------------------------------------------

    async def _listen_loop(self, room_id: str, stop: asyncio.Event) -> None:
        """Connect, listen, reconnect on failure."""
        backoff = self.INITIAL_BACKOFF
        url = f"{self._base_url}/ws/rooms/{room_id}?token={self._token}"

        while not stop.is_set():
            try:
                self._state.connection_status = "reconnecting"
                log.info("WS connecting to %s", url)

                async with ws_connect(url) as ws:
                    self._state.connection_status = "connected"
                    backoff = self.INITIAL_BACKOFF  # reset on success
                    log.info("WS connected to room %s", room_id)

                    await self._receive_loop(ws, room_id, stop)

            except asyncio.CancelledError:
                log.info("WS task cancelled for room %s", room_id)
                break
            except Exception as exc:
                log.warning("WS error room %s: %s", room_id, exc)
                self._state.connection_status = "reconnecting"

            if stop.is_set():
                break

            # Exponential back-off before reconnect
            log.info("WS reconnecting in %.1fs …", backoff)
            try:
                await asyncio.wait_for(stop.wait(), timeout=backoff)
                break  # stop was set during wait
            except asyncio.TimeoutError:
                pass  # timeout expired, retry
            backoff = min(backoff * self.BACKOFF_FACTOR, self.MAX_BACKOFF)

        self._state.connection_status = "disconnected"

    async def _receive_loop(
        self,
        ws,
        room_id: str,
        stop: asyncio.Event,
    ) -> None:
        """Read messages from an open WebSocket until closed or stopped."""
        while not stop.is_set():
            try:
                raw = await asyncio.wait_for(ws.recv(), timeout=1.0)
            except asyncio.TimeoutError:
                continue  # just a poll interval, check stop flag
            except Exception:
                raise  # will be caught by _listen_loop for reconnect

            self._handle_message(raw, room_id)

    def _handle_message(self, raw: str, room_id: str) -> None:
        """Parse a single WS frame and update chat_state.

        The backend publishes raw JSON dicts via Redis:
            {"id", "room_id", "user_id", "username", "content", "created_at"}

        We also support an optional envelope:
            {"event": "new_message", "data": {…}}
        """
        try:
            payload = json.loads(raw)
        except json.JSONDecodeError:
            log.warning("WS non-JSON frame: %s", raw[:120])
            return

        # Unwrap optional envelope
        if isinstance(payload, dict) and "event" in payload and "data" in payload:
            event = payload["event"]
            data = payload["data"]
        else:
            event = "new_message"
            data = payload

        if event != "new_message":
            log.debug("WS ignoring event %s", event)
            return

        if not isinstance(data, dict):
            return

        # Determine which room the message belongs to
        msg_room = data.get("room_id", room_id)

        # Resolve sender: prefer username, resolve user_id via session
        sender = data.get("username", "")
        uid = data.get("user_id", "")
        if not sender and uid:
            if self._session and uid == getattr(self._session, "user_id", None):
                sender = getattr(self._session, "username", "") or uid[:8]
            else:
                sender = uid[:8]

        is_me = bool(self._session and uid == getattr(self._session, "user_id", None))
        msg = Message(
            id=data.get("id"),
            sender=sender,
            content=data.get("content", ""),
            timestamp=data.get("created_at"),
            is_me=is_me,
        )

        # Update state (not UI) — deduplicate by message id
        existing_ids = {
            m.id for m in self._state.messages_by_room.get(msg_room, []) if m.id
        }
        if msg.id and msg.id in existing_ids:
            log.debug("WS skipping duplicate message %s", msg.id)
            return

        self._state.messages_by_room.setdefault(msg_room, []).append(msg)

        # Mark as unread if not the active room
        if msg_room != self._state.active_room:
            self._state.mark_unread(msg_room)
            # Bell notification for messages in inactive rooms (not our own)
            if not is_me:
                import sys
                try:
                    sys.stdout.write("\a")
                    sys.stdout.flush()
                except Exception:
                    pass

        # Notify listener (UI) immediately
        if self._on_message is not None:
            try:
                self._on_message(msg_room)
            except Exception:
                pass
