"""Shared helpers for CLI commands.

Every command that needs authentication should call ``require_session()``
which loads persisted tokens and returns an ``APIClient`` ready to use.
"""

from __future__ import annotations

import asyncio
import sys
from functools import wraps
from typing import Any, Callable, TypeVar

import click

from client.services.api_client import APIClient, APIError, AuthenticationError, NetworkError
from client.state.token_store import load_tokens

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
    """Decorator that catches API errors and prints friendly messages."""

    @wraps(fn)
    async def wrapper(*args: Any, **kwargs: Any) -> Any:
        try:
            return await fn(*args, **kwargs)
        except AuthenticationError:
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
