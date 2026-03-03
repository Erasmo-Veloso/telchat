"""User commands: show, update, password, search, list, deactivate, activate."""

from __future__ import annotations

import click

from client.cli.helpers import async_cmd, handle_errors, require_session


@click.group()
def user() -> None:
    """Manage your user profile."""


# ── implemented ──────────────────────────────────────────────────────

@user.command("show")
@async_cmd
@handle_errors
async def show_user() -> None:
    """Show your profile (same as whoami)."""
    client = require_session()
    me = await client.get_me()
    click.echo(f"ID:       {me.get('id', '?')}")
    click.echo(f"Username: {me.get('username', '?')}")
    click.echo(f"Email:    {me.get('email', '?')}")
    click.echo(f"Status:   {me.get('status', '?')}")
    click.echo(f"Criado:   {me.get('created_at', '?')}")


# ── stubs (backend não suporta ainda) ────────────────────────────────

@user.command("update")
@async_cmd
async def update_user() -> None:
    """Update profile fields (not yet supported by backend)."""
    click.secho("⚠ Atualização de perfil ainda não implementada no backend.", fg="yellow")


@user.command("password")
@async_cmd
async def change_password() -> None:
    """Change your password (not yet supported by backend)."""
    click.secho("⚠ Troca de senha ainda não implementada no backend.", fg="yellow")


@user.command("search")
@click.argument("query")
@async_cmd
async def search_users(query: str) -> None:
    """Search for users (not yet supported by backend)."""
    click.secho("⚠ Busca de usuários ainda não implementada no backend.", fg="yellow")


@user.command("list")
@async_cmd
async def list_users() -> None:
    """List all users — admin only (not yet supported by backend)."""
    click.secho("⚠ Listagem de usuários ainda não implementada no backend.", fg="yellow")


@user.command("deactivate")
@click.argument("user_id")
@async_cmd
async def deactivate_user(user_id: str) -> None:
    """Deactivate a user — admin only (not yet supported by backend)."""
    click.secho("⚠ Desativação de usuário ainda não implementada no backend.", fg="yellow")


@user.command("activate")
@click.argument("user_id")
@async_cmd
async def activate_user(user_id: str) -> None:
    """Activate a user — admin only (not yet supported by backend)."""
    click.secho("⚠ Ativação de usuário ainda não implementada no backend.", fg="yellow")
