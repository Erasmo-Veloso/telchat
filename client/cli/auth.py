"""Auth commands: login, logout, whoami, register."""

from __future__ import annotations

import click
from rich.console import Console
from rich.table import Table

from client.cli.helpers import async_cmd, handle_errors, require_session, get_refresh_token, inject_app_cmd
from client.constants import APP_CMD
from client.services.api_client import APIClient
from client.state.token_store import save_tokens, clear_tokens

console = Console()


@click.command()
@click.option("-e", "--email", required=True, prompt="Email", help="Email do utilizador")
@async_cmd
@handle_errors
@inject_app_cmd
async def login(email: str) -> None:
    """Autenticar e guardar sessão.

    \b
    Exemplos:
      {cmd} login -e user@example.com
    """
    password = click.prompt("Password", hide_input=True)
    client = APIClient()
    tokens = await client.login(email, password)
    access = tokens.get("access_token", "")
    refresh = tokens.get("refresh_token", "")
    save_tokens(access, refresh)
    click.secho(f"Autenticado como {email}", fg="green")


@click.command()
@click.option("-u", "--username", required=True, prompt="Username", help="Nome de utilizador (3-32 chars)")
@click.option("-e", "--email", required=True, prompt="Email", help="Email do utilizador")
@async_cmd
@handle_errors
@inject_app_cmd
async def register(username: str, email: str) -> None:
    """Criar conta nova e autenticar.

    \b
    Exemplos:
      {cmd} register -u joao -e joao@example.com
    """
    password = click.prompt("Password", hide_input=True)
    password_confirm = click.prompt("Confirmar password", hide_input=True)
    if password != password_confirm:
        click.secho("As passwords não coincidem", fg="red", err=True)
        raise SystemExit(1)
    client = APIClient()
    tokens = await client.register(username, email, password)
    access = tokens.get("access_token", "")
    refresh = tokens.get("refresh_token", "")
    save_tokens(access, refresh)
    click.secho(f"Conta criada e autenticado como {username}", fg="green")


@click.command()
@async_cmd
@handle_errors
@inject_app_cmd
async def logout() -> None:
    """Terminar sessão e apagar tokens locais.

    \b
    Exemplos:
      {cmd} logout
    """
    client = require_session()
    rt = get_refresh_token()
    if rt:
        await client.logout(rt)
    clear_tokens()
    click.secho("Logout realizado.", fg="green")


@click.command()
@async_cmd
@handle_errors
@inject_app_cmd
async def whoami() -> None:
    """Mostrar o utilizador autenticado.

    \b
    Exemplos:
      {cmd} whoami
    """
    client = require_session()
    me = await client.get_me()

    table = Table(title="Sessão atual", show_lines=False)
    table.add_column("Campo", style="bold")
    table.add_column("Valor")
    table.add_row("ID", me.get("id", "?"))
    table.add_row("Username", me.get("username", "?"))
    table.add_row("Email", me.get("email", "?"))
    table.add_row("Status", me.get("status", "?"))
    console.print(table)

    rooms = me.get("rooms", [])
    if rooms:
        rt = Table(title=f"Salas ({len(rooms)})", show_lines=False)
        rt.add_column("Nome", style="bold cyan")
        rt.add_column("Tipo", style="dim")
        rt.add_column("Cargo", style="dim")
        for r in rooms:
            rt.add_row(r.get("name", "?"), r.get("type", "?"), r.get("role", "?"))
        console.print(rt)
