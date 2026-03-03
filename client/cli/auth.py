"""Auth commands: login, logout, whoami, register."""

from __future__ import annotations

import click

from client.cli.helpers import async_cmd, handle_errors, require_session, get_refresh_token
from client.services.api_client import APIClient
from client.state.token_store import save_tokens, clear_tokens


@click.command()
@click.option("-e", "--email", required=True, prompt="Email", help="Email do usuário")
@async_cmd
@handle_errors
async def login(email: str) -> None:
    """Authenticate and persist session tokens."""
    password = click.prompt("Password", hide_input=True)
    client = APIClient()
    tokens = await client.login(email, password)
    access = tokens.get("access_token", "")
    refresh = tokens.get("refresh_token", "")
    save_tokens(access, refresh)
    click.secho(f"✔ Autenticado como {email}", fg="green")


@click.command()
@click.option("-u", "--username", required=True, prompt="Username", help="Nome de utilizador (3-32 chars)")
@click.option("-e", "--email", required=True, prompt="Email", help="Email do utilizador")
@async_cmd
@handle_errors
async def register(username: str, email: str) -> None:
    """Create a new account and persist session tokens."""
    password = click.prompt("Password", hide_input=True)
    password_confirm = click.prompt("Confirm password", hide_input=True)
    if password != password_confirm:
        click.secho("✖ As passwords não coincidem", fg="red", err=True)
        raise SystemExit(1)
    client = APIClient()
    tokens = await client.register(username, email, password)
    access = tokens.get("access_token", "")
    refresh = tokens.get("refresh_token", "")
    save_tokens(access, refresh)
    click.secho(f"✔ Conta criada e autenticado como {username}", fg="green")


@click.command()
@async_cmd
@handle_errors
async def logout() -> None:
    """Revoke session and clear local tokens."""
    client = require_session()
    rt = get_refresh_token()
    if rt:
        await client.logout(rt)
    clear_tokens()
    click.secho("✔ Logout realizado", fg="green")


@click.command()
@async_cmd
@handle_errors
async def whoami() -> None:
    """Show the currently authenticated user."""
    client = require_session()
    me = await client.get_me()
    click.echo(f"ID:       {me.get('id', '?')}")
    click.echo(f"Username: {me.get('username', '?')}")
    click.echo(f"Email:    {me.get('email', '?')}")
    click.echo(f"Status:   {me.get('status', '?')}")
    rooms = me.get("rooms", [])
    if rooms:
        click.echo(f"Rooms:    {len(rooms)}")
        for r in rooms:
            click.echo(f"  - {r.get('name', '?')} ({r.get('type', '?')}) [{r.get('role', '?')}]")
