from typing import Any, Dict, Optional

import httpx


class APIError(Exception):
    pass


class AuthenticationError(APIError):
    """Raised when the server returns 401 Unauthorized (token expired / invalid)."""
    pass


class NetworkError(APIError):
    """Raised on connectivity issues (timeout, DNS, connection refused)."""
    pass


class APIClient:
    """REST API client using httpx.AsyncClient.

    Methods perform network I/O and raise `APIError` on failures.
    Accepts an optional bearer token which will be attached to requests.
    """

    def __init__(self, base_url: str = "http://localhost:8000/api/v1", token: str | None = None):
        self.base_url = base_url
        self.token = token

    def _build_headers(self) -> dict:
        headers = {"Accept": "application/json"}
        if self.token:
            headers["Authorization"] = f"Bearer {self.token}"
        return headers

    @staticmethod
    def _raise_for_error(exc: Exception) -> None:
        """Convert httpx exceptions into typed APIError subclasses."""
        if isinstance(exc, httpx.HTTPStatusError):
            status = exc.response.status_code
            detail: Any = None
            try:
                detail = exc.response.json()
            except Exception:
                detail = exc.response.text
            if status == 401:
                raise AuthenticationError(
                    f"Sessão expirada ou token inválido (401): {detail}"
                ) from exc
            raise APIError(f"HTTP {status}: {detail}") from exc

        if isinstance(exc, httpx.TimeoutException):
            raise NetworkError(
                "Tempo limite excedido — o servidor não respondeu a tempo"
            ) from exc
        if isinstance(exc, httpx.ConnectError):
            raise NetworkError(
                "Não foi possível conectar ao servidor — verifique se está em execução"
            ) from exc
        if isinstance(exc, httpx.RequestError):
            raise NetworkError(f"Erro de rede: {exc}") from exc

        raise APIError(str(exc)) from exc

    async def login(self, email: str, password: str, timeout: float = 10.0) -> Dict[str, Optional[str]]:
        """Authenticate with the backend and return tokens.

        Raises APIError on network or HTTP errors.
        """
        url = f"{self.base_url}/auth/login"
        async with httpx.AsyncClient(timeout=timeout) as client:
            try:
                resp = await client.post(url, json={"email": email, "password": password})
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)

            try:
                data = resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

            return {
                "access_token": data.get("access_token"),
                "refresh_token": data.get("refresh_token"),
            }

    async def get_me(self, timeout: float = 10.0) -> Dict[str, Any]:
        """Fetch the authenticated user's profile via GET /auth/me.

        Returns dict with id, username, email, status, rooms, etc.
        """
        url = f"{self.base_url}/auth/me"
        headers = self._build_headers()
        async with httpx.AsyncClient(timeout=timeout, headers=headers) as client:
            try:
                resp = await client.get(url)
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)

            try:
                return resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

    async def get_rooms(self, timeout: float = 10.0) -> Any:
        """Fetch available rooms from the backend.

        Returns a list of room names. Raises `APIError` on failure.
        """
        url = f"{self.base_url}/rooms"
        headers = self._build_headers()
        async with httpx.AsyncClient(timeout=timeout, headers=headers) as client:
            try:
                resp = await client.get(url)
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)

            try:
                data = resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

            # Normalize response into a list of room dicts.
            # Backend returns: [{"id":..., "name":..., "type":..., ...}]
            if isinstance(data, dict) and "rooms" in data:
                data = data["rooms"]

            if isinstance(data, list):
                rooms = []
                for item in data:
                    if isinstance(item, dict):
                        rooms.append({
                            "id": item.get("id", ""),
                            "name": item.get("name", ""),
                            "type": item.get("type", "public"),
                        })
                    else:
                        rooms.append({"id": str(item), "name": str(item), "type": "public"})
                return rooms

            raise APIError("Unexpected response format for rooms")

    async def get_room_messages(self, room_id: str, limit: int = 50, before: str | None = None, timeout: float = 10.0) -> Any:
        """Fetch messages for a specific room by room_id (UUID).

        Uses cursor-based pagination via `before` (message id).
        Returns a list of message dicts. Raises APIError on failure.
        """
        url = f"{self.base_url}/rooms/{room_id}/messages?limit={limit}"
        if before:
            url += f"&before={before}"
        headers = self._build_headers()
        async with httpx.AsyncClient(timeout=timeout, headers=headers) as client:
            try:
                resp = await client.get(url)
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)

            try:
                data = resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

            # Expecting a list of messages
            if isinstance(data, list):
                return data
            if isinstance(data, dict) and "messages" in data:
                return data["messages"]
            raise APIError("Unexpected response format for room messages")

    async def create_room(self, name: str, room_type: str = "public", timeout: float = 10.0) -> Any:
        """Create a new room on the backend.

        `room_type` should be either 'public' or 'private'. Returns the
        created room representation (dict) on success. Payload uses the
        `type` field as required by the API.
        """
        url = f"{self.base_url}/rooms"
        payload = {"name": name, "type": room_type}
        headers = self._build_headers()
        async with httpx.AsyncClient(timeout=timeout, headers=headers) as client:
            try:
                resp = await client.post(url, json=payload)
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)

            try:
                data = resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

            return data

    # ------------------------------------------------------------------
    # Auth – register / logout / refresh
    # ------------------------------------------------------------------

    async def register(self, username: str, email: str, password: str, timeout: float = 10.0) -> Dict[str, Optional[str]]:
        """Register a new user. Returns tokens on success."""
        url = f"{self.base_url}/auth/register"
        async with httpx.AsyncClient(timeout=timeout) as client:
            try:
                resp = await client.post(url, json={
                    "username": username, "email": email, "password": password,
                })
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)
            try:
                data = resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")
            return {
                "access_token": data.get("access_token"),
                "refresh_token": data.get("refresh_token"),
            }

    async def logout(self, refresh_token: str, timeout: float = 10.0) -> None:
        """Revoke the refresh token on the server."""
        url = f"{self.base_url}/auth/logout"
        headers = self._build_headers()
        async with httpx.AsyncClient(timeout=timeout, headers=headers) as client:
            try:
                resp = await client.post(url, json={"refresh_token": refresh_token})
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)

    # ------------------------------------------------------------------
    # Rooms – member management
    # ------------------------------------------------------------------

    async def get_room(self, room_id: str, timeout: float = 10.0) -> Any:
        """Fetch a single room by id."""
        url = f"{self.base_url}/rooms/{room_id}"
        headers = self._build_headers()
        async with httpx.AsyncClient(timeout=timeout, headers=headers) as client:
            try:
                resp = await client.get(url)
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)
            try:
                return resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

    async def add_room_member(self, room_id: str, user_id: str, timeout: float = 10.0) -> Any:
        """Add a user to a room. Requires owner/admin role."""
        url = f"{self.base_url}/rooms/{room_id}/members/{user_id}"
        headers = self._build_headers()
        async with httpx.AsyncClient(timeout=timeout, headers=headers) as client:
            try:
                resp = await client.post(url)
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)
            try:
                return resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

    async def remove_room_member(self, room_id: str, user_id: str, timeout: float = 10.0) -> None:
        """Remove a user from a room."""
        url = f"{self.base_url}/rooms/{room_id}/members/{user_id}"
        headers = self._build_headers()
        async with httpx.AsyncClient(timeout=timeout, headers=headers) as client:
            try:
                resp = await client.delete(url)
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)
    async def send_message(self, room_id: str, content: str, timeout: float = 10.0) -> Any:
        """Send a message to a room via POST /{room_id}/messages.

        Returns the created message dict on success.
        """
        url = f"{self.base_url}/rooms/{room_id}/messages"
        payload = {"content": content}
        headers = self._build_headers()
        async with httpx.AsyncClient(timeout=timeout, headers=headers) as client:
            try:
                resp = await client.post(url, json=payload)
                resp.raise_for_status()
            except (httpx.HTTPStatusError, httpx.RequestError) as exc:
                self._raise_for_error(exc)

            try:
                data = resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

            return data
