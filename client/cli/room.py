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
@click.option("--private", "room_type", flag_value="private", default=False, help="Create a private room")
@async_cmd
@handle_errors
async def create_room(name: str, room_type: str | bool) -> None:
    """Create a new room."""
    rtype = room_type if isinstance(room_type, str) else "public"
    client = require_session()
    data = await client.create_room(name, room_type=rtype)
    click.secho(f"✔ Sala criada: {data.get('name', name)} ({data.get('id', '?')})", fg="green")


@room.command("members")
@click.argument("name")
@async_cmd
@handle_errors
async def list_members(name: str) -> None:
    """List members of a room (by room name)."""
    client = require_session()
    room_id = await _resolve_room_id(client, name)
    # The /me endpoint returns rooms with roles, but listing all members
    # of a room requires a dedicated endpoint that doesn't exist yet.
    # For now show info from the room itself.
    me = await client.get_me()
    my_rooms = {r["id"]: r for r in me.get("rooms", [])}
    info = my_rooms.get(room_id)
    if info:
        click.echo(f"Sala: {info.get('name')}  Tipo: {info.get('type')}  Seu role: {info.get('role')}")
    click.secho("⚠ Listagem completa de membros ainda não suportada pelo backend.", fg="yellow")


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


# ── stubs (backend não suporta ainda) ────────────────────────────────

@room.command("delete")
@click.argument("name")
@async_cmd
async def delete_room(name: str) -> None:
    """Delete a room (not yet supported by backend)."""
    click.secho("⚠ Endpoint DELETE /rooms/{id} ainda não implementado no backend.", fg="yellow")


@room.command("search")
@click.argument("query")
@async_cmd
async def search_rooms(query: str) -> None:
    """Search rooms by name (not yet supported by backend)."""
    click.secho("⚠ Busca de salas ainda não implementada no backend.", fg="yellow")


@room.command("ban")
@click.argument("room_name")
@click.argument("user_id")
@async_cmd
async def ban_user(room_name: str, user_id: str) -> None:
    """Ban a user from a room (not yet supported by backend)."""
    click.secho("⚠ Ban de usuários ainda não implementado no backend.", fg="yellow")


@room.command("unban")
@click.argument("room_name")
@click.argument("user_id")
@async_cmd
async def unban_user(room_name: str, user_id: str) -> None:
    """Unban a user from a room (not yet supported by backend)."""
    click.secho("⚠ Unban de usuários ainda não implementado no backend.", fg="yellow")


# ── helpers ──────────────────────────────────────────────────────────

async def _resolve_room_id(client, name: str) -> str:
    """Resolve a room name to its UUID. Exits if not found."""
    rooms = await client.get_rooms()
    for r in rooms:
        if r.get("name") == name or r.get("id") == name:
            return r["id"]
    click.secho(f"✖ Sala não encontrada: {name}", fg="red", err=True)
    raise SystemExit(1)
