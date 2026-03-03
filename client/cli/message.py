"""Message commands: send, list, search, delete, edit."""

from __future__ import annotations

import click

from client.cli.helpers import async_cmd, handle_errors, require_session


@click.group()
def message() -> None:
    """Send and manage messages."""


# ── helpers ──────────────────────────────────────────────────────────

async def _resolve_room_id(client, name: str) -> str:
    """Resolve a room name to its UUID. Exits if not found."""
    rooms = await client.get_rooms()
    for r in rooms:
        if r.get("name") == name or r.get("id") == name:
            return r["id"]
    click.secho(f"✖ Sala não encontrada: {name}", fg="red", err=True)
    raise SystemExit(1)


def _format_ts(ts: str | None) -> str:
    """Extract HH:MM from an ISO timestamp."""
    if not ts:
        return "??:??"
    try:
        # "2026-03-02T12:01:33.123456+00:00" → "12:01"
        return ts[11:16]
    except Exception:
        return ts[:5]


# ── implemented ──────────────────────────────────────────────────────

@message.command("send")
@click.argument("room_name")
@click.argument("content")
@async_cmd
@handle_errors
async def send_message(room_name: str, content: str) -> None:
    """Send a message to a room.

    Example: chat message send backend "Deploy feito"
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    data = await client.send_message(room_id, content)
    click.secho("✔ Message sent", fg="green")


@message.command("list")
@click.argument("room_name")
@click.option("--limit", default=20, show_default=True, help="Number of messages to fetch")
@async_cmd
@handle_errors
async def list_messages(room_name: str, limit: int) -> None:
    """List recent messages in a room.

    Example: chat message list backend --limit 10
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    msgs = await client.get_room_messages(room_id, limit=limit)
    if not msgs:
        click.echo("Nenhuma mensagem.")
        return
    # Messages come in desc order from API — reverse for chronological display
    for m in reversed(msgs):
        ts = _format_ts(m.get("created_at"))
        uid = m.get("user_id", "?")[:8]
        content = m.get("content", "")
        click.echo(f"  [{ts}] {uid}: {content}")


@message.command("search")
@click.argument("room_name")
@click.argument("query")
@click.option("--limit", default=20, show_default=True, help="Max results")
@async_cmd
@handle_errors
async def search_messages(room_name: str, query: str, limit: int) -> None:
    """Search messages in a room.

    Example: chat message search backend "deploy"
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    msgs = await client.search_messages(room_id, query, limit=limit)
    if not msgs:
        click.echo("Nenhuma mensagem encontrada.")
        return
    for m in msgs:
        ts = _format_ts(m.get("created_at"))
        uid = m.get("user_id", "?")[:8]
        mid = m.get("id", "?")[:8]
        content = m.get("content", "")
        click.echo(f"  [{ts}] {uid} ({mid}): {content}")


@message.command("delete")
@click.argument("room_name")
@click.argument("message_id")
@async_cmd
@handle_errors
async def delete_message(room_name: str, message_id: str) -> None:
    """Delete a message."""
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    await client.delete_message(room_id, message_id)
    click.secho("✔ Mensagem apagada.", fg="green")


@message.command("edit")
@click.argument("room_name")
@click.argument("message_id")
@click.argument("new_content")
@async_cmd
@handle_errors
async def edit_message(room_name: str, message_id: str, new_content: str) -> None:
    """Edit a message.

    Example: chat message edit backend <msg-id> "texto corrigido"
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    data = await client.edit_message(room_id, message_id, new_content)
    click.secho("✔ Mensagem editada.", fg="green")
