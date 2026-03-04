"""User commands: show, update, password, search, list, deactivate, activate."""

from __future__ import annotations

import click
from rich.console import Console
from rich.table import Table

from client.cli.helpers import async_cmd, handle_errors, require_session, resolve_username
from client.cli.completions import complete_usernames

console = Console()


@click.group()
def user() -> None:
    """Gerir o teu perfil e utilizadores.

    \b
    Exemplos:
      chat user show
      chat user search joao
      chat user update -u novo_nome
    """


# ── commands ─────────────────────────────────────────────────────────

@user.command("show")
@async_cmd
@handle_errors
async def show_user() -> None:
    """Mostrar o teu perfil."""
    client = require_session()
    me = await client.get_me()

    table = Table(title="O teu perfil", show_lines=False)
    table.add_column("Campo", style="bold")
    table.add_column("Valor")
    table.add_row("ID", me.get("id", "?"))
    table.add_row("Username", me.get("username", "?"))
    table.add_row("Email", me.get("email", "?"))
    table.add_row("Status", me.get("status", "?"))
    table.add_row("Criado em", me.get("created_at", "?"))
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


@user.command("update")
@click.option("-u", "--username", default=None, help="Novo username")
@click.option("-e", "--email", default=None, help="Novo email")
@async_cmd
@handle_errors
async def update_user(username: str | None, email: str | None) -> None:
    """Atualizar o teu perfil (username e/ou email).

    \b
    Exemplos:
      chat user update -u novo_nome
      chat user update -e novo@email.com
    """
    if username is None and email is None:
        click.secho("Informa pelo menos --username ou --email.", fg="yellow")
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
    """Alterar a tua senha.

    \b
    Exemplos:
      chat user password
    """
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
    """Pesquisar utilizadores por username.

    \b
    Exemplos:
      chat user search joao
      chat user search mar
    """
    client = require_session()
    results = await client.search_users(query)
    if not results:
        click.echo("Nenhum utilizador encontrado.")
        return
    table = Table(title=f"Resultados para '{query}'", show_lines=False)
    table.add_column("Username", style="bold cyan")
    table.add_column("ID", style="dim")
    for u in results:
        table.add_row(u.get("username", "?"), u.get("id", "?"))
    console.print(table)


@user.command("list")
@async_cmd
@handle_errors
async def list_users() -> None:
    """Listar todos os utilizadores (apenas admin)."""
    client = require_session()
    users = await client.list_all_users()
    if not users:
        click.echo("Nenhum utilizador.")
        return
    table = Table(title="Todos os utilizadores", show_lines=False)
    table.add_column("Username", style="bold cyan")
    table.add_column("Status", style="dim")
    table.add_column("Admin", style="dim")
    table.add_column("ID", style="dim")
    for u in users:
        admin = "✔" if u.get("is_admin") else ""
        table.add_row(
            u.get("username", "?"),
            u.get("status", "?"),
            admin,
            u.get("id", "?"),
        )
    console.print(table)


@user.command("deactivate")
@click.argument("username", shell_complete=complete_usernames)
@click.option("-y", "--yes", is_flag=True, help="Confirmar sem perguntar")
@async_cmd
@handle_errors
async def deactivate_user(username: str, yes: bool) -> None:
    """Desativar um utilizador (apenas admin).

    Aceita username ou UUID.

    \b
    Exemplos:
      chat user deactivate troll123
      chat user deactivate troll123 -y
    """
    if not yes:
        click.confirm(f"Desativar o utilizador '{username}'?", abort=True)
    client = require_session()
    user_id = await resolve_username(client, username)
    await client.deactivate_user(user_id)
    click.secho(f"✔ Utilizador '{username}' desativado.", fg="green")


@user.command("activate")
@click.argument("username", shell_complete=complete_usernames)
@async_cmd
@handle_errors
async def activate_user(username: str) -> None:
    """Ativar um utilizador (apenas admin).

    Aceita username ou UUID.

    \b
    Exemplos:
      chat user activate joao
    """
    client = require_session()
    user_id = await resolve_username(client, username)
    await client.activate_user(user_id)
    click.secho(f"✔ Utilizador '{username}' ativado.", fg="green")
