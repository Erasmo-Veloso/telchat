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


# ── commands ─────────────────────────────────────────────────────────

@user.command("update")
@click.option("-u", "--username", default=None, help="New username")
@click.option("-e", "--email", default=None, help="New email")
@async_cmd
@handle_errors
async def update_user(username: str | None, email: str | None) -> None:
    """Update your profile (username and/or email)."""
    if username is None and email is None:
        click.secho("Informe pelo menos --username ou --email.", fg="yellow")
        return
    client = require_session()
    data = await client.update_profile(username=username, email=email)
    click.secho("✔ Perfil atualizado.", fg="green")
    if data:
        click.echo(f"  Username: {data.get('username', '?')}")
        click.echo(f"  Email:    {data.get('email', '?')}")


@user.command("password")
@async_cmd
@handle_errors
async def change_password() -> None:
    """Change your password."""
    current = click.prompt("Senha atual", hide_input=True)
    new_pw = click.prompt("Nova senha", hide_input=True)
    confirm = click.prompt("Confirmar nova senha", hide_input=True)
    if new_pw != confirm:
        click.secho("✖ As senhas não coincidem.", fg="red")
        raise SystemExit(1)
    client = require_session()
    await client.change_password(current, new_pw)
    click.secho("✔ Senha alterada com sucesso.", fg="green")


@user.command("search")
@click.argument("query")
@async_cmd
@handle_errors
async def search_users(query: str) -> None:
    """Search for users by username."""
    client = require_session()
    results = await client.search_users(query)
    if not results:
        click.echo("Nenhum usuário encontrado.")
        return
    for u in results:
        uid = u.get("id", "?")
        uname = u.get("username", "?")
        click.echo(f"  {uname:<24} {uid}")


@user.command("list")
@async_cmd
@handle_errors
async def list_users() -> None:
    """List all users (admin only)."""
    client = require_session()
    users = await client.list_all_users()
    if not users:
        click.echo("Nenhum usuário.")
        return
    for u in users:
        uid = u.get("id", "?")
        uname = u.get("username", "?")
        status = u.get("status", "?")
        admin = " [admin]" if u.get("is_admin") else ""
        click.echo(f"  {uname:<20} {status:<10} {uid}{admin}")


@user.command("deactivate")
@click.argument("user_id")
@async_cmd
@handle_errors
async def deactivate_user(user_id: str) -> None:
    """Deactivate a user (admin only)."""
    client = require_session()
    await client.deactivate_user(user_id)
    click.secho(f"✔ Usuário {user_id} desativado.", fg="green")


@user.command("activate")
@click.argument("user_id")
@async_cmd
@handle_errors
async def activate_user(user_id: str) -> None:
    """Activate a user (admin only)."""
    client = require_session()
    await client.activate_user(user_id)
    click.secho(f"✔ Usuário {user_id} ativado.", fg="green")
