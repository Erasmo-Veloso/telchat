"""Shell completion helpers for Click CLI.

Provides tab-completion for room names and usernames by querying
the backend API.  Safe to import even if the user is not logged in
(completions will simply return an empty list).
"""

from __future__ import annotations

import asyncio
from typing import Any

from click.shell_completion import CompletionItem


def complete_room_names(ctx: Any, param: Any, incomplete: str) -> list[CompletionItem]:
    """Complete room names from the user's joined rooms."""
    try:
        from client.state.token_store import load_tokens
        from client.services.api_client import APIClient

        tokens = load_tokens()
        token = tokens.get("access_token")
        if not token:
            return []

        client = APIClient(token=token)
        rooms = asyncio.run(client.get_rooms())
        return [
            CompletionItem(r["name"], help=r.get("type", ""))
            for r in rooms
            if r.get("name", "").startswith(incomplete)
        ]
    except Exception:
        return []


def complete_usernames(ctx: Any, param: Any, incomplete: str) -> list[CompletionItem]:
    """Complete usernames by searching the backend."""
    if len(incomplete) < 1:
        return []
    try:
        from client.state.token_store import load_tokens
        from client.services.api_client import APIClient

        tokens = load_tokens()
        token = tokens.get("access_token")
        if not token:
            return []

        client = APIClient(token=token)
        users = asyncio.run(client.search_users(incomplete))
        if isinstance(users, list):
            return [
                CompletionItem(u["username"])
                for u in users
                if u.get("username", "").startswith(incomplete)
            ]
    except Exception:
        pass
    return []
