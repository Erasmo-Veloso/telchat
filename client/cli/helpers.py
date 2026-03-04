"""Shared helpers for CLI commands.

Every command that needs authentication should call ``require_session()``
which loads persisted tokens and returns an ``APIClient`` ready to use.

``handle_errors`` auto-refreshes tokens on 401 before giving up.
``resolve_username`` converts a username string to a UUID via the API.
"""

from __future__ import annotations

import asyncio
import sys
from functools import wraps
from typing import Any, Callable, TypeVar

import click

from client.services.api_client import APIClient, APIError, AuthenticationError, NetworkError
from client.state.token_store import load_tokens, save_tokens

F = TypeVar("F", bound=Callable[..., Any])


def async_cmd(fn: F) -> F:
    """Decorator that lets a click command be an ``async def``."""

    @wraps(fn)
    def wrapper(*args: Any, **kwargs: Any) -> Any:
        return asyncio.run(fn(*args, **kwargs))

    return wrapper  # type: ignore[return-value]


def require_session() -> APIClient:
    """Load tokens from disk and return an authenticated APIClient.

    Exits with an error message if not logged in.
    """
    tokens = load_tokens()
    token = tokens.get("access_token")
    if not token:
        click.secho("✖ Não autenticado. Execute:  chat login", fg="red", err=True)
        sys.exit(1)
    return APIClient(token=token)


def handle_errors(fn: F) -> F:
    """Decorator that catches API errors and prints friendly messages.

    On ``AuthenticationError`` tries a token refresh once before failing.
    """

    @wraps(fn)
    async def wrapper(*args: Any, **kwargs: Any) -> Any:
        try:
            return await fn(*args, **kwargs)
        except AuthenticationError:
            # --- auto-refresh attempt ---
            tokens = load_tokens()
            rt = tokens.get("refresh_token")
            if rt:
                try:
                    client = APIClient()
                    new = await client.refresh_tokens(rt)
                    at = new.get("access_token", "")
                    nrt = new.get("refresh_token", "")
                    if at:
                        save_tokens(at, nrt or "")
                        # Retry — require_session() will reload the new token
                        return await fn(*args, **kwargs)
                except Exception:
                    pass
            click.secho("✖ Sessão expirada. Execute:  chat login", fg="red", err=True)
            sys.exit(1)
        except NetworkError as exc:
            click.secho(f"✖ Erro de rede: {exc}", fg="red", err=True)
            sys.exit(1)
        except APIError as exc:
            click.secho(f"✖ Erro: {exc}", fg="red", err=True)
            sys.exit(1)

    return wrapper  # type: ignore[return-value]


def get_refresh_token() -> str | None:
    """Return persisted refresh token (if any)."""
    return load_tokens().get("refresh_token")


async def resolve_username(client: APIClient, username_or_id: str) -> str:
    """Resolve a username to its UUID.

    If *username_or_id* looks like a UUID (36 chars, 4 hyphens) it is
    returned unchanged.  Otherwise calls ``GET /users?search=`` and picks
    the exact match.  Exits with an error if not found.
    """
    # Fast path: already a UUID
    if len(username_or_id) == 36 and username_or_id.count("-") == 4:
        return username_or_id

    results = await client.search_users(username_or_id)
    if isinstance(results, list):
        for u in results:
            if u.get("username", "").lower() == username_or_id.lower():
                return u["id"]
    click.secho(f"✖ Utilizador não encontrado: {username_or_id}", fg="red", err=True)
    raise SystemExit(1)
