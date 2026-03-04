"""Room commands: list, create, delete, info, leave, members, add, remove, ban, unban, search."""

from __future__ import annotations

import click
from rich.console import Console
from rich.table import Table

from client.cli.helpers import async_cmd, handle_errors, require_session, resolve_username, inject_app_cmd
from client.cli.completions import complete_room_names, complete_usernames
from client.constants import APP_CMD

console = Console()


@click.group(help=f"""Gerir salas de chat.

\b
Exemplos:
  {APP_CMD} room list
  {APP_CMD} room create minha-sala
  {APP_CMD} room info backend
  {APP_CMD} room leave geral
""")
def room() -> None:
    pass


# ── commands ─────────────────────────────────────────────────────────

@room.command("list")
@async_cmd
@handle_errors
async def list_rooms() -> None:
    """Listar salas a que pertences."""
    client = require_session()
    rooms = await client.get_rooms()
    if not rooms:
        click.echo("Nenhuma sala encontrada.")
        return
    table = Table(title="As tuas salas", show_lines=False)
    table.add_column("Nome", style="bold cyan")
    table.add_column("Tipo", style="dim")
    table.add_column("ID", style="dim")
    for r in rooms:
        table.add_row(r["name"], r.get("type", "?"), r["id"])
    console.print(table)


@room.command("create")
@click.argument("name")
@click.option("--private", "room_type", flag_value="private", default="public", help="Criar sala privada")
@async_cmd
@handle_errors
@inject_app_cmd
async def create_room(name: str, room_type: str) -> None:
    """Criar uma nova sala.

    \b
    Exemplos:
      {cmd} room create backend
      {cmd} room create segredos --private
    """
    client = require_session()
    data = await client.create_room(name, room_type=room_type)
    click.secho(f"Sala criada: {data.get('name', name)} ({data.get('id', '?')})", fg="green")


@room.command("info")
@click.argument("name", shell_complete=complete_room_names)
@async_cmd
@handle_errors
@inject_app_cmd
async def room_info(name: str) -> None:
    """Mostrar detalhes de uma sala.

    \b
    Exemplos:
      {cmd} room info backend
      {cmd} room info <room-uuid>
    """
    client = require_session()
    room_id = await _resolve_room_id(client, name)
    data = await client.get_room(room_id)
    members = await client.list_room_members(room_id)

    table = Table(title=f"Sala: {data.get('name', name)}", show_lines=False)
    table.add_column("Campo", style="bold")
    table.add_column("Valor")
    table.add_row("ID", data.get("id", "?"))
    table.add_row("Nome", data.get("name", "?"))
    table.add_row("Tipo", data.get("type", "?"))
    table.add_row("Criada em", data.get("created_at", "?"))
    table.add_row("Membros", str(len(members)) if members else "0")
    console.print(table)

    if members:
        mt = Table(title="Membros", show_lines=False)
        mt.add_column("Utilizador", style="bold cyan")
        mt.add_column("Cargo", style="dim")
        mt.add_column("Entrou em", style="dim")
        for m in members:
            uname = m.get("username", m.get("user_id", "?")[:8] if m.get("user_id") else "?")
            mt.add_row(uname, m.get("role", ""), m.get("joined_at", "?"))
        console.print(mt)


@room.command("leave")
@click.argument("name", shell_complete=complete_room_names)
@click.option("-y", "--yes", is_flag=True, help="Confirmar sem perguntar")
@async_cmd
@handle_errors
@inject_app_cmd
async def leave_room(name: str, yes: bool) -> None:
    """Sair de uma sala.

    \b
    Exemplos:
      {cmd} room leave geral
      {cmd} room leave backend -y
    """
    if not yes:
        click.confirm(f"Queres sair da sala '{name}'?", abort=True)
    client = require_session()
    room_id = await _resolve_room_id(client, name)
    me = await client.get_me()
    my_id = me.get("id", "")
    await client.remove_room_member(room_id, my_id)
    click.secho(f"Saíste da sala '{name}'.", fg="green")


@room.command("members")
@click.argument("name", shell_complete=complete_room_names)
@async_cmd
@handle_errors
@inject_app_cmd
async def list_members(name: str) -> None:
    """Listar membros de uma sala.

    \b
    Exemplos:
      {cmd} room members backend
    """
    client = require_session()
    room_id = await _resolve_room_id(client, name)
    members = await client.list_room_members(room_id)
    if not members:
        click.echo("Nenhum membro encontrado.")
        return
    table = Table(title=f"Membros de '{name}'", show_lines=False)
    table.add_column("Utilizador", style="bold cyan")
    table.add_column("Cargo", style="dim")
    table.add_column("ID", style="dim")
    for m in members:
        uid = m.get("id", m.get("user_id", "?"))
        uname = m.get("username", uid[:8] if uid != "?" else "?")
        table.add_row(uname, m.get("role", ""), uid)
    console.print(table)


@room.command("add")
@click.argument("room_name", shell_complete=complete_room_names)
@click.argument("username", shell_complete=complete_usernames)
@async_cmd
@handle_errors
@inject_app_cmd
async def add_member(room_name: str, username: str) -> None:
    """Adicionar um utilizador a uma sala (owner/admin).

    Aceita username ou UUID.

    \b
    Exemplos:
      {cmd} room add backend joao
      {cmd} room add backend <user-uuid>
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    user_id = await resolve_username(client, username)
    await client.add_room_member(room_id, user_id)
    click.secho(f"Utilizador '{username}' adicionado à sala '{room_name}'.", fg="green")


@room.command("remove")
@click.argument("room_name", shell_complete=complete_room_names)
@click.argument("username", shell_complete=complete_usernames)
@click.option("-y", "--yes", is_flag=True, help="Confirmar sem perguntar")
@async_cmd
@handle_errors
@inject_app_cmd
async def remove_member(room_name: str, username: str, yes: bool) -> None:
    """Remover um utilizador de uma sala.

    Aceita username ou UUID.

    \b
    Exemplos:
      {cmd} room remove backend joao
    """
    if not yes:
        click.confirm(f"Remover '{username}' da sala '{room_name}'?", abort=True)
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    user_id = await resolve_username(client, username)
    await client.remove_room_member(room_id, user_id)
    click.secho(f"Utilizador '{username}' removido da sala '{room_name}'.", fg="green")


@room.command("delete")
@click.argument("name", shell_complete=complete_room_names)
@click.option("-y", "--yes", is_flag=True, help="Confirmar sem perguntar")
@async_cmd
@handle_errors
@inject_app_cmd
async def delete_room(name: str, yes: bool) -> None:
    """Apagar uma sala (apenas o dono).

    \b
    Exemplos:
      {cmd} room delete teste
      {cmd} room delete teste -y
    """
    if not yes:
        click.confirm(
            f"Tens a certeza que queres apagar a sala '{name}'? Esta ação é irreversível.",
            abort=True,
        )
    client = require_session()
    room_id = await _resolve_room_id(client, name)
    await client.delete_room(room_id)
    click.secho(f"Sala '{name}' apagada.", fg="green")


@room.command("search")
@click.argument("query")
@async_cmd
@handle_errors
@inject_app_cmd
async def search_rooms(query: str) -> None:
    """Pesquisar salas por nome.

    \b
    Exemplos:
      {cmd} room search back
    """
    client = require_session()
    results = await client.search_rooms(query)
    if not results:
        click.echo("Nenhuma sala encontrada.")
        return
    table = Table(title=f"Resultados para '{query}'", show_lines=False)
    table.add_column("Nome", style="bold cyan")
    table.add_column("Tipo", style="dim")
    table.add_column("ID", style="dim")
    for r in results:
        table.add_row(r.get("name", "?"), r.get("type", "?"), r.get("id", "?"))
    console.print(table)


@room.command("ban")
@click.argument("room_name", shell_complete=complete_room_names)
@click.argument("username", shell_complete=complete_usernames)
@click.option("-y", "--yes", is_flag=True, help="Confirmar sem perguntar")
@async_cmd
@handle_errors
@inject_app_cmd
async def ban_user(room_name: str, username: str, yes: bool) -> None:
    """Banir um utilizador de uma sala.

    Aceita username ou UUID.

    \b
    Exemplos:
      {cmd} room ban backend troll123
    """
    if not yes:
        click.confirm(f"Banir '{username}' da sala '{room_name}'?", abort=True)
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    user_id = await resolve_username(client, username)
    await client.ban_room_member(room_id, user_id)
    click.secho(f"Utilizador '{username}' banido da sala '{room_name}'.", fg="green")


@room.command("unban")
@click.argument("room_name", shell_complete=complete_room_names)
@click.argument("username", shell_complete=complete_usernames)
@async_cmd
@handle_errors
@inject_app_cmd
async def unban_user(room_name: str, username: str) -> None:
    """Remover ban de um utilizador.

    Aceita username ou UUID.

    \b
    Exemplos:
      {cmd} room unban backend joao
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    user_id = await resolve_username(client, username)
    await client.unban_room_member(room_id, user_id)
    click.secho(f"Ban removido para '{username}' na sala '{room_name}'.", fg="green")


# ── helpers ──────────────────────────────────────────────────────────

async def _resolve_room_id(client, name: str) -> str:
    """Resolve a room name to its UUID. Exits if not found."""
    rooms = await client.get_rooms()
    for r in rooms:
        if r.get("name") == name or r.get("id") == name:
            return r["id"]
    click.secho(f"Sala não encontrada: {name}", fg="red", err=True)
    raise SystemExit(1)
