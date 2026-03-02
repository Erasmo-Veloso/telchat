from typing import Any, Dict, Optional

import httpx


class APIError(Exception):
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

    async def login(self, email: str, password: str, timeout: float = 10.0) -> Dict[str, Optional[str]]:
        """Authenticate with the backend and return tokens.

        Raises APIError on network or HTTP errors.
        """
        url = f"{self.base_url}/auth/login"
        async with httpx.AsyncClient(timeout=timeout) as client:
            try:
                resp = await client.post(url, json={"email": email, "password": password})
                resp.raise_for_status()
            except httpx.HTTPStatusError as exc:
                # Provide useful message including body when available
                detail = None
                try:
                    detail = exc.response.json()
                except Exception:
                    detail = exc.response.text
                raise APIError(f"HTTP {exc.response.status_code}: {detail}") from exc
            except httpx.RequestError as exc:
                raise APIError(f"Request error: {exc}") from exc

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
            except httpx.HTTPStatusError as exc:
                detail = None
                try:
                    detail = exc.response.json()
                except Exception:
                    detail = exc.response.text
                raise APIError(f"HTTP {exc.response.status_code}: {detail}") from exc
            except httpx.RequestError as exc:
                raise APIError(f"Request error: {exc}") from exc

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
            except httpx.HTTPStatusError as exc:
                detail = None
                try:
                    detail = exc.response.json()
                except Exception:
                    detail = exc.response.text
                raise APIError(f"HTTP {exc.response.status_code}: {detail}") from exc
            except httpx.RequestError as exc:
                raise APIError(f"Request error: {exc}") from exc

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
            except httpx.HTTPStatusError as exc:
                detail = None
                try:
                    detail = exc.response.json()
                except Exception:
                    detail = exc.response.text
                raise APIError(f"HTTP {exc.response.status_code}: {detail}") from exc
            except httpx.RequestError as exc:
                raise APIError(f"Request error: {exc}") from exc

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
            except httpx.HTTPStatusError as exc:
                detail = None
                try:
                    detail = exc.response.json()
                except Exception:
                    detail = exc.response.text
                raise APIError(f"HTTP {exc.response.status_code}: {detail}") from exc
            except httpx.RequestError as exc:
                raise APIError(f"Request error: {exc}") from exc

            try:
                data = resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

            return data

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
            except httpx.HTTPStatusError as exc:
                detail = None
                try:
                    detail = exc.response.json()
                except Exception:
                    detail = exc.response.text
                raise APIError(f"HTTP {exc.response.status_code}: {detail}") from exc
            except httpx.RequestError as exc:
                raise APIError(f"Request error: {exc}") from exc

            try:
                data = resp.json()
            except Exception:
                raise APIError("Invalid JSON response from server")

            return data
