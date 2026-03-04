"""Message commands: send, list, search, delete, edit."""

from __future__ import annotations

import click
from rich.console import Console
from rich.table import Table

from client.cli.helpers import async_cmd, handle_errors, require_session, inject_app_cmd
from client.cli.completions import complete_room_names
from client.constants import APP_CMD

console = Console()


@click.group(help=f"""Enviar e gerir mensagens.

\b
Exemplos:
  {APP_CMD} message send backend "olá pessoal"
  {APP_CMD} message list backend --limit 20
  {APP_CMD} message search backend "deploy"
""")
def message() -> None:
    pass


# ── helpers ──────────────────────────────────────────────────────────

async def _resolve_room_id(client, name: str) -> str:
    """Resolve a room name to its UUID. Exits if not found."""
    rooms = await client.get_rooms()
    for r in rooms:
        if r.get("name") == name or r.get("id") == name:
            return r["id"]
    click.secho(f"Sala não encontrada: {name}", fg="red", err=True)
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


def _match_partial_id(full_id: str, partial: str) -> bool:
    """Check if a partial ID matches the start of a full UUID."""
    return full_id.lower().startswith(partial.lower())


async def _resolve_message_id(client, room_id: str, partial_id: str) -> str:
    """Resolve a partial message ID to a full UUID.

    If the partial_id looks like a full UUID (36 chars), return as-is.
    Otherwise, fetch recent messages and find the match.
    """
    if len(partial_id) == 36 and partial_id.count("-") == 4:
        return partial_id

    msgs = await client.get_room_messages(room_id, limit=100)
    matches = [
        m.get("id") for m in msgs
        if m.get("id") and _match_partial_id(m["id"], partial_id)
    ]
    if len(matches) == 1:
        return matches[0]
    if len(matches) > 1:
        click.secho(
            f"ID ambíguo '{partial_id}' — corresponde a {len(matches)} mensagens. Usa mais caracteres.",
            fg="red", err=True,
        )
        raise SystemExit(1)
    click.secho(f"Mensagem não encontrada: {partial_id}", fg="red", err=True)
    raise SystemExit(1)


# ── commands ─────────────────────────────────────────────────────────

@message.command("send")
@click.argument("room_name", shell_complete=complete_room_names)
@click.argument("content")
@async_cmd
@handle_errors
@inject_app_cmd
async def send_message(room_name: str, content: str) -> None:
    """Enviar uma mensagem para uma sala.

    \b
    Exemplos:
      {cmd} message send backend "Deploy feito"
      {cmd} message send geral "bom dia!"
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    await client.send_message(room_id, content)
    click.secho("Mensagem enviada.", fg="green")


@message.command("list")
@click.argument("room_name", shell_complete=complete_room_names)
@click.option("--limit", "-n", default=20, show_default=True, help="Número de mensagens")
@click.option("--before", "before_id", default=None, help="Buscar mensagens antes deste ID (paginação)")
@async_cmd
@handle_errors
@inject_app_cmd
async def list_messages(room_name: str, limit: int, before_id: str | None) -> None:
    """Listar mensagens recentes de uma sala.

    \b
    Exemplos:
      {cmd} message list backend
      {cmd} message list backend --limit 50
      {cmd} message list backend --before <msg-id>
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)

    # Resolve partial --before id
    if before_id:
        before_id = await _resolve_message_id(client, room_id, before_id)

    msgs = await client.get_room_messages(room_id, limit=limit, before=before_id)
    if not msgs:
        click.echo("Nenhuma mensagem.")
        return

    table = Table(
        title=f"Mensagens — {room_name}",
        show_lines=False, show_edge=False, pad_edge=False,
    )
    table.add_column("Hora", style="dim", width=5)
    table.add_column("ID", style="dim", width=8)
    table.add_column("Autor", style="bold cyan", max_width=16)
    table.add_column("Mensagem")

    # Messages come in desc order from API — reverse for chronological display
    for m in reversed(msgs):
        ts = _format_ts(m.get("created_at"))
        username = m.get("username") or (m.get("user_id", "?")[:8])
        mid = (m.get("id") or "?")[:8]
        content = m.get("content", "")
        table.add_row(ts, mid, username, content)
    console.print(table)

    # Hint for pagination
    if len(msgs) == limit and msgs:
        oldest = msgs[-1]  # msgs is still in API order (desc), so last = oldest
        oldest_id = oldest.get("id", "")
        if oldest_id:
            click.echo(f"\n  💡 Para ver mais: {APP_CMD} message list {room_name} --before {oldest_id[:8]}")


@message.command("search")
@click.argument("room_name", shell_complete=complete_room_names)
@click.argument("query")
@click.option("--limit", "-n", default=20, show_default=True, help="Máximo de resultados")
@async_cmd
@handle_errors
@inject_app_cmd
async def search_messages(room_name: str, query: str, limit: int) -> None:
    """Pesquisar mensagens numa sala.

    \b
    Exemplos:
      {cmd} message search backend "deploy"
      {cmd} message search geral "reunião" --limit 5
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    msgs = await client.search_messages(room_id, query, limit=limit)
    if not msgs:
        click.echo("Nenhuma mensagem encontrada.")
        return

    table = Table(
        title=f"Resultados para '{query}'",
        show_lines=False, show_edge=False, pad_edge=False,
    )
    table.add_column("Hora", style="dim", width=5)
    table.add_column("ID", style="dim", width=8)
    table.add_column("Autor", style="bold cyan", max_width=16)
    table.add_column("Mensagem")

    for m in msgs:
        ts = _format_ts(m.get("created_at"))
        username = m.get("username") or (m.get("user_id", "?")[:8])
        mid = (m.get("id") or "?")[:8]
        content = m.get("content", "")
        table.add_row(ts, mid, username, content)
    console.print(table)


@message.command("delete")
@click.argument("room_name", shell_complete=complete_room_names)
@click.argument("message_id")
@click.option("-y", "--yes", is_flag=True, help="Confirmar sem perguntar")
@async_cmd
@handle_errors
@inject_app_cmd
async def delete_message(room_name: str, message_id: str, yes: bool) -> None:
    """Apagar uma mensagem.

    Aceita IDs parciais (primeiros 8 caracteres).

    \b
    Exemplos:
      {cmd} message delete backend a1b2c3d4
      {cmd} message delete backend a1b2c3d4 -y
    """
    if not yes:
        click.confirm(f"Apagar mensagem '{message_id}'?", abort=True)
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    full_id = await _resolve_message_id(client, room_id, message_id)
    await client.delete_message(room_id, full_id)
    click.secho("Mensagem apagada.", fg="green")


@message.command("edit")
@click.argument("room_name", shell_complete=complete_room_names)
@click.argument("message_id")
@click.argument("new_content")
@async_cmd
@handle_errors
@inject_app_cmd
async def edit_message(room_name: str, message_id: str, new_content: str) -> None:
    """Editar uma mensagem.

    Aceita IDs parciais (primeiros 8 caracteres).

    \b
    Exemplos:
      {cmd} message edit backend a1b2c3d4 "texto corrigido"
    """
    client = require_session()
    room_id = await _resolve_room_id(client, room_name)
    full_id = await _resolve_message_id(client, room_id, message_id)
    await client.edit_message(room_id, full_id, new_content)
    click.secho("Mensagem editada.", fg="green")
