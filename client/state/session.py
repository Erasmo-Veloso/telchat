from typing import Optional


class Session:
    """Holds in-memory authentication/session info for the client.

    Tokens are kept only in memory and never written to disk.
    """

    def __init__(self, access_token: Optional[str] = None, refresh_token: Optional[str] = None) -> None:
        self.access_token: Optional[str] = access_token
        self.refresh_token: Optional[str] = refresh_token
        # User profile data (populated from /auth/me)
        self.user_id: Optional[str] = None
        self.username: Optional[str] = None
        self.email: Optional[str] = None

    def set_tokens(self, access_token: Optional[str], refresh_token: Optional[str]) -> None:
        self.access_token = access_token
        self.refresh_token = refresh_token

    def set_user(self, user_id: str, username: str, email: str = "") -> None:
        self.user_id = user_id
        self.username = username
        self.email = email

    def clear(self) -> None:
        self.access_token = None
        self.refresh_token = None
        self.user_id = None
        self.username = None
        self.email = None

    def is_authenticated(self) -> bool:
        return bool(self.access_token)
