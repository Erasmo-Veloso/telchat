"""Room commands: list, create, delete, members, add, remove, ban, unban, search."""

from __future__ import annotations

import click

from client.cli.helpers import async_cmd, handle_errors, require_session


@click.group()
def room() -> None:
    """Manage chat rooms."""


# ── implemented ──────────────────────────────────────────────────────

@room.command("list")
@async_cmd
@handle_errors
async def list_rooms() -> None:
    """List rooms you belong to."""
    client = require_session()
    rooms = await client.get_rooms()
    if not rooms:
        click.echo("Nenhuma sala encontrada.")
        return
    for r in rooms:
        tag = f"[{r.get('type', '?')}]"
        click.echo(f"  {r['name']:<24} {tag:<12} {r['id']}")


@room.command("create")
@click.argument("name")
@click.option("--private", "room_type", flag_value="private", default="public", help="Create a private room")
@async_cmd
@handle_errors
async def create_room(name: str, room_type: str) -> None:
    """Create a new room."""
    client = require_session()
    data = await client.create_room(name, room_type=room_type)
    click.secho(f"✔ Sala criada: {data.get('name', name)} ({data.get('id', '?')})", fg="green")


@room.command("members")
@click.argument("name")
@async_cmd
@handle_errors
async def list_members(name: str) -> None:
    """List members of a room (by room name)."""
    client = require_session()
    room_id = await _resolve_room_id(client, name)
    members = await client.list_room_members(room_id)
    if not members:
        click.echo("Nenhum membro encontrado.")
        return
    for m in members:
        uid = m.get("id", m.get("user_id", "?"))
        uname = m.get("username", "?")
        role = m.get("role", "")
        click.echo(f"  {uname:<20} {role:<10} {uid}")


@room.command("add")
@click.argument("room_name")
@click.argument("user_id")
@async_cmd
@handle_errors
async def add_member(room_name: str, user_id: str) -> None:
    """Add a user to a room (owner/admin only)."""
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    data = await client.add_room_member(room_id, user_id)
    click.secho(f"✔ Usuário {user_id} adicionado à sala {room_name}", fg="green")


@room.command("remove")
@click.argument("room_name")
@click.argument("user_id")
@async_cmd
@handle_errors
async def remove_member(room_name: str, user_id: str) -> None:
    """Remove a user from a room."""
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    await client.remove_room_member(room_id, user_id)
    click.secho(f"✔ Usuário {user_id} removido da sala {room_name}", fg="green")


@room.command("delete")
@click.argument("name")
@async_cmd
@handle_errors
async def delete_room(name: str) -> None:
    """Delete a room (owner only)."""
    client = require_session()
    room_id = await _resolve_room_id(client, name)
    await client.delete_room(room_id)
    click.secho(f"✔ Sala '{name}' apagada.", fg="green")


@room.command("search")
@click.argument("query")
@async_cmd
@handle_errors
async def search_rooms(query: str) -> None:
    """Search rooms by name."""
    client = require_session()
    results = await client.search_rooms(query)
    if not results:
        click.echo("Nenhuma sala encontrada.")
        return
    for r in results:
        tag = f"[{r.get('type', '?')}]"
        click.echo(f"  {r.get('name', '?'):<24} {tag:<12} {r.get('id', '?')}")


@room.command("ban")
@click.argument("room_name")
@click.argument("user_id")
@async_cmd
@handle_errors
async def ban_user(room_name: str, user_id: str) -> None:
    """Ban a user from a room."""
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    await client.ban_room_member(room_id, user_id)
    click.secho(f"✔ Usuário {user_id} banido da sala {room_name}.", fg="green")


@room.command("unban")
@click.argument("room_name")
@click.argument("user_id")
@async_cmd
@handle_errors
async def unban_user(room_name: str, user_id: str) -> None:
    """Unban a user from a room."""
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    await client.unban_room_member(room_id, user_id)
    click.secho(f"✔ Ban removido para {user_id} na sala {room_name}.", fg="green")


# ── helpers ──────────────────────────────────────────────────────────

async def _resolve_room_id(client, name: str) -> str:
    """Resolve a room name to its UUID. Exits if not found."""
    rooms = await client.get_rooms()
    for r in rooms:
        if r.get("name") == name or r.get("id") == name:
            return r["id"]
    click.secho(f"✖ Sala não encontrada: {name}", fg="red", err=True)
    raise SystemExit(1)
